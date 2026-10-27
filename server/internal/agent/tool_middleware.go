package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"server-greate/internal/domain"
)

type ArgField struct {
	Type     string
	Required bool
}

// Tool is a named extension point. No production tools are registered yet.
type Tool struct {
	Name         string
	Deferred     bool
	Change       bool
	TargetType   string
	Permission   string
	RepeatPolicy string
	AuditFields  []string
	Timeout      time.Duration
	Schema       map[string]ArgField
	Validate     func(domain.ToolCall) error
	InScope      func(domain.TrustedContext, domain.ToolCall) bool
	Precheck     func(context.Context, domain.ToolCall) error
	Execute      func(context.Context, domain.ToolCall) (string, error)
	ExecuteRich  func(context.Context, domain.ToolCall) (ToolExecution, error)
	Verify       func(context.Context, domain.ToolCall) error
}

type ToolExecution struct {
	Output    string
	Artifacts []ArtifactRef
}

func (t Tool) ValidateSpec() error {
	if t.Name == "" || t.TargetType == "" || t.Schema == nil || t.InScope == nil || (t.Execute == nil && t.ExecuteRich == nil) || t.Timeout <= 0 {
		return errors.New("tool requires name, target type, argument schema, scope, timeout and executor")
	}
	if t.Execute != nil && t.ExecuteRich != nil {
		return errors.New("tool must use exactly one executor")
	}
	for _, field := range t.Schema {
		switch field.Type {
		case "string", "number", "boolean", "object", "array":
		default:
			return errors.New("unsupported argument schema type")
		}
	}
	if t.Change && (t.Permission == "" || t.RepeatPolicy != "never-retry" || len(t.AuditFields) == 0 || t.Precheck == nil || t.Verify == nil) {
		return errors.New("changing tool requires permission, precheck, repeat policy, audit fields and verification")
	}
	return nil
}

type ToolErrorKind string

const (
	ToolNeedsInput   ToolErrorKind = "needs_input"
	ToolRetryable    ToolErrorKind = "retryable"
	ToolManualReview ToolErrorKind = "manual_review"
	ToolTimeout      ToolErrorKind = "timeout"
)

type ToolError struct {
	Kind ToolErrorKind
	Err  error
}

func (e ToolError) Error() string {
	if e.Err == nil {
		return string(e.Kind)
	}
	return e.Err.Error()
}
func (e ToolError) Unwrap() error { return e.Err }

func classifyToolError(err error) ToolErrorKind {
	var typed ToolError
	if errors.As(err, &typed) {
		return typed.Kind
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ToolTimeout
	}
	return ToolManualReview
}

var secretPattern = regexp.MustCompile(`(?i)(password|token|secret|api[_-]?key)\s*[:=]\s*[^\s,;]+`)
var bearerPattern = regexp.MustCompile(`(?i)Bearer\s+[^\s,;]+`)
var roleMarkerPattern = regexp.MustCompile(`(?im)<\|im_(?:start|end)\|>|\[/?INST\]|<</?SYS>>|^\s*(?:system|developer|assistant)\s*:`)

func redact(s string) string {
	s = secretPattern.ReplaceAllString(s, "${1}=[REDACTED]")
	return bearerPattern.ReplaceAllString(s, "Bearer [REDACTED]")
}

func sanitizeExternal(s string) string {
	return roleMarkerPattern.ReplaceAllString(redact(s), "[external text]")
}

func bounded(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	s = redact(s)
	if len(s) > limit {
		const suffix = " [truncated]"
		cut := limit - len(suffix)
		if cut < 0 {
			cut = 0
		}
		for cut > 0 && !utf8.ValidString(s[:cut]) {
			cut--
		}
		if limit < len(suffix) {
			return s[:limit]
		}
		s = s[:cut] + suffix
	}
	return s
}

func (a *Agent) toolArgumentValidation(frame *toolFrame) error {
	tool, ok := a.tools[frame.call.Name]
	if !ok {
		return errors.New("unknown tool")
	}
	frame.tool = tool
	if frame.call.Target == "" || frame.call.Name == "" {
		return errors.New("missing tool target or name")
	}
	var arguments map[string]json.RawMessage
	if err := json.Unmarshal(frame.call.Arguments, &arguments); err != nil || arguments == nil {
		return errors.New("tool arguments must be a JSON object")
	}
	for key, field := range tool.Schema {
		value, present := arguments[key]
		if !present {
			if field.Required {
				return fmt.Errorf("missing required argument %s", key)
			}
			continue
		}
		var decoded any
		if err := json.Unmarshal(value, &decoded); err != nil {
			return err
		}
		matched := false
		switch field.Type {
		case "string":
			_, matched = decoded.(string)
		case "number":
			_, matched = decoded.(float64)
		case "boolean":
			_, matched = decoded.(bool)
		case "object":
			_, matched = decoded.(map[string]any)
		case "array":
			_, matched = decoded.([]any)
		}
		if !matched {
			return fmt.Errorf("invalid type for argument %s", key)
		}
	}
	for key := range arguments {
		if _, ok := tool.Schema[key]; !ok {
			return fmt.Errorf("unknown tool argument %s", key)
		}
	}
	if tool.Validate != nil {
		return tool.Validate(frame.call)
	}
	return nil
}

func (a *Agent) toolAuthorization(frame *toolFrame) error {
	t := &frame.run.task
	trusted := frame.run.trusted
	if t.UserID != trusted.UserID || t.Environment != trusted.Environment {
		return errors.New("task identity or environment changed")
	}
	if !trusted.AllowedTools[frame.call.Name] {
		return errors.New("tool is not allowed")
	}
	if frame.tool.Deferred && !slices.Contains(t.PromotedTools, frame.call.Name) {
		return errors.New("deferred tool has not been promoted")
	}
	if frame.tool.Change && !trusted.Permissions[frame.tool.Permission] {
		return errors.New("tool permission not granted")
	}
	if !frame.tool.InScope(trusted, frame.call) {
		return errors.New("tool target outside authorized scope")
	}
	if t.Plan == nil || frame.index < 0 || frame.index >= len(t.Plan.Calls) {
		return errors.New("tool call absent from plan")
	}
	planned, err := json.Marshal(t.Plan.Calls[frame.index])
	if err != nil {
		return err
	}
	actual, err := json.Marshal(frame.call)
	if err != nil {
		return err
	}
	if string(planned) != string(actual) {
		return errors.New("tool call differs from plan")
	}
	copy := *t.Plan
	if err := copy.Seal(t.Environment); err != nil {
		return err
	}
	if copy.Digest != t.Plan.Digest {
		return errors.New("plan digest changed")
	}
	if frame.tool.Change && !validApproval(*t) {
		return errors.New("approved plan required")
	}
	return nil
}

func (a *Agent) toolIdempotency(frame *toolFrame) error {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s", frame.run.task.ID, frame.index, frame.run.task.Plan.Digest)))
	frame.actionID = hex.EncodeToString(h[:16])
	for _, action := range frame.run.task.Actions {
		if action.ID == frame.actionID {
			return errors.New("action already recorded; automatic replay denied")
		}
	}
	if frame.tool.Precheck != nil {
		ctx, cancel := context.WithTimeout(frame.run.ctx, frame.tool.Timeout)
		defer cancel()
		if err := frame.tool.Precheck(ctx, frame.resolvedCall); err != nil {
			return fmt.Errorf("tool precheck failed: %w", err)
		}
	}
	return nil
}

func (a *Agent) toolTimeout(frame *toolFrame) {
	timeout := frame.tool.Timeout
	if timeout > a.limits.ToolTimeout {
		timeout = a.limits.ToolTimeout
	}
	ctx, cancel := context.WithTimeout(frame.run.ctx, timeout)
	defer cancel()
	select {
	case a.toolSlots <- struct{}{}:
	case <-ctx.Done():
		frame.err = ctx.Err()
		return
	}
	type outcome struct {
		execution ToolExecution
		err       error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() { <-a.toolSlots }()
		defer func() {
			if recover() != nil {
				done <- outcome{err: errors.New("tool adapter panicked")}
			}
		}()
		var execution ToolExecution
		var err error
		if frame.tool.ExecuteRich != nil {
			execution, err = frame.tool.ExecuteRich(ctx, frame.resolvedCall)
		} else {
			execution.Output, err = frame.tool.Execute(ctx, frame.resolvedCall)
		}
		if err == nil && ctx.Err() == nil && frame.tool.Verify != nil {
			err = frame.tool.Verify(ctx, frame.resolvedCall)
		}
		done <- outcome{execution, err}
	}()
	select {
	case result := <-done:
		frame.result.Output = result.execution.Output
		frame.result.Artifacts = result.execution.Artifacts
		frame.err = result.err
		if ctx.Err() != nil {
			frame.err = ctx.Err()
			frame.unknown = true
		}
	case <-ctx.Done():
		frame.err = ctx.Err()
		frame.unknown = true
	}
}

func (a *Agent) toolOutputBudget(frame *toolFrame) {
	frame.result.Output = bounded(frame.result.Output, a.limits.MaxOutputBytes)
}

func (a *Agent) toolResultSanitization(frame *toolFrame) {
	frame.result.Output = bounded(sanitizeExternal(frame.result.Output), a.limits.MaxOutputBytes)
	frame.result.Untrusted = true
}

func (a *Agent) toolAuditStart(frame *toolFrame) error {
	if frame.index >= 0 && frame.index < len(frame.run.task.Todos) {
		frame.run.task.Todos[frame.index].State = "running"
	}
	argsHash := sha256.Sum256(frame.call.Arguments)
	resolvedHash := sha256.Sum256(frame.resolvedCall.Arguments)
	frame.run.task.Actions = append(frame.run.task.Actions, domain.Action{
		ID: frame.actionID, Name: frame.call.Name, Target: frame.call.Target,
		ArgumentsDigest: hex.EncodeToString(argsHash[:]), State: "started", StartedAt: time.Now().UTC(),
		ResolvedArgumentsDigest: hex.EncodeToString(resolvedHash[:]),
		AuditFields:             append([]string(nil), frame.tool.AuditFields...),
	})
	return a.store.Save(frame.run.task)
}

func (a *Agent) toolAuditFinish(frame *toolFrame) error {
	actions := frame.run.task.Actions
	if len(actions) == 0 || actions[len(actions)-1].ID != frame.actionID {
		return errors.New("action receipt missing")
	}
	action := &actions[len(actions)-1]
	action.EndedAt = time.Now().UTC()
	action.Evidence = frame.result.Output
	action.Artifacts = make([]domain.Artifact, len(frame.result.Artifacts))
	for i, artifact := range frame.result.Artifacts {
		action.Artifacts[i] = domain.Artifact{ID: artifact.ID, MediaType: artifact.MediaType, Size: artifact.Size}
	}
	if frame.err != nil {
		if frame.index >= 0 && frame.index < len(frame.run.task.Todos) {
			frame.run.task.Todos[frame.index].State = "failed"
		}
		action.Error = frame.result.Error
		action.ErrorKind = frame.result.ErrorKind
		if frame.unknown {
			action.State = "unknown"
		} else {
			action.State = "failed"
		}
	} else {
		if frame.index >= 0 && frame.index < len(frame.run.task.Todos) {
			frame.run.task.Todos[frame.index].State = "verified"
		}
		action.State = "verified"
	}
	return a.store.Save(frame.run.task)
}

func (a *Agent) toolProgressStart(frame *toolFrame) error {
	frame.run.task.Record("tool_started", "Tool invocation recorded: "+frame.call.Name)
	return a.store.Save(frame.run.task)
}

func (a *Agent) toolProgressFinish(frame *toolFrame) error {
	if frame.err != nil {
		frame.run.task.Record("tool_failed", "Tool ended without verified success: "+frame.call.Name)
	} else {
		frame.run.task.Record("tool_verified", "Tool verified: "+frame.call.Name)
	}
	return a.store.Save(frame.run.task)
}

func (a *Agent) toolErrorHandling(frame *toolFrame) {
	frame.result.ErrorKind = string(classifyToolError(frame.err))
	frame.result.Error = bounded(frame.err.Error(), 1024)
	if a.services.RedactPII {
		frame.result.Error = redactPII(frame.result.Error)
	}
	frame.err = ToolError{Kind: ToolErrorKind(frame.result.ErrorKind), Err: errors.New(frame.result.Error)}
}
