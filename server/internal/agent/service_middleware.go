package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"server-greate/internal/domain"
)

var emailPattern = regexp.MustCompile(`(?i)\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}\b`)
var phonePattern = regexp.MustCompile(`\b1[3-9][0-9]{9}\b`)
var skillNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
var extensionNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
var artifactIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)

func validSkillName(name string) bool     { return skillNamePattern.MatchString(name) }
func validExtensionName(name string) bool { return extensionNamePattern.MatchString(name) }

func (a *Agent) skillActivation(frame *modelFrame) error {
	for _, name := range frame.run.task.ActiveSkills {
		if !validSkillName(name) {
			return errors.New("invalid active skill name")
		}
		skill, err := a.services.Skills.Load(frame.run.ctx, name)
		if err != nil {
			return fmt.Errorf("skill load failed: %w", err)
		}
		if skill.Name != name || len(skill.Content) > 8192 {
			return errors.New("invalid skill catalog entry")
		}
		skill.Content = bounded(sanitizeExternal(skill.Content), 8192)
		skill.AllowedTools = nil
		frame.input.ActiveSkills = append(frame.input.ActiveSkills, skill)
	}
	return nil
}

func (a *Agent) skillToolPolicy(frame *modelFrame) error {
	if len(frame.run.task.ActiveSkills) == 0 {
		return nil
	}
	visible := frame.input.AvailableTools[:0]
	for _, name := range frame.input.AvailableTools {
		if slices.Contains(frame.run.task.SkillTools, name) {
			visible = append(visible, name)
		} else {
			delete(frame.input.AvailableToolSchemas, name)
		}
	}
	frame.input.AvailableTools = visible
	return nil
}

func (a *Agent) deferredToolFilter(frame *modelFrame) error {
	visible := frame.input.AvailableTools[:0]
	for _, name := range frame.input.AvailableTools {
		tool := a.tools[name]
		if !tool.Deferred || slices.Contains(frame.run.task.PromotedTools, name) {
			visible = append(visible, name)
		} else {
			delete(frame.input.AvailableToolSchemas, name)
		}
	}
	frame.input.AvailableTools = visible
	return nil
}

func (a *Agent) skillToolAuthorization(frame *toolFrame) error {
	if len(frame.run.task.ActiveSkills) > 0 && !slices.Contains(frame.run.task.SkillTools, frame.call.Name) {
		return errors.New("tool is outside active skill policy")
	}
	return nil
}

func redactPII(value string) string {
	value = emailPattern.ReplaceAllString(value, "[REDACTED_EMAIL]")
	return phonePattern.ReplaceAllString(value, "[REDACTED_PHONE]")
}

func (a *Agent) knowledgeScope(frame *modelFrame) error {
	trusted := frame.run.trusted
	chunks, err := a.services.Knowledge.Search(frame.run.ctx, trusted.UserID, trusted.Environment, frame.input.Prompt)
	if err != nil {
		return fmt.Errorf("knowledge lookup failed: %w", err)
	}
	if len(chunks) > 8 {
		chunks = chunks[:8]
	}
	for _, chunk := range chunks {
		if chunk.UserID != trusted.UserID || chunk.Environment != trusted.Environment {
			return errors.New("knowledge provider returned content outside task scope")
		}
		frame.input.Knowledge = append(frame.input.Knowledge, KnowledgeExcerpt{
			Source: bounded(sanitizeExternal(chunk.Source), 256),
			Text:   bounded(sanitizeExternal(chunk.Text), 2048),
		})
	}
	return nil
}

func (a *Agent) summarization(frame *modelFrame) error {
	encoded, err := json.Marshal(frame.input)
	if err != nil {
		return err
	}
	if len(encoded) <= a.limits.MaxContextBytes {
		return nil
	}
	summary, err := a.services.Summarizer.Summarize(frame.run.ctx, frame.input)
	if err != nil {
		return fmt.Errorf("context summarization failed: %w", err)
	}
	if strings.TrimSpace(summary) == "" {
		return errors.New("context summarizer returned an empty summary")
	}
	frame.input.Summary = bounded(sanitizeExternal(summary), a.limits.MaxContextBytes/2)
	frame.input.Results = nil
	frame.input.Knowledge = nil
	return nil
}

func (a *Agent) systemMessageCoalescing(frame *modelFrame) error {
	if len(frame.input.SystemMessages) == 0 {
		return nil
	}
	parts := make([]string, 0, len(frame.input.SystemMessages))
	for _, message := range frame.input.SystemMessages {
		if trimmed := strings.TrimSpace(message); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	frame.input.SystemMessage = strings.Join(parts, "\n\n")
	frame.input.SystemMessages = nil
	return nil
}

func (a *Agent) piiBeforeModel(frame *modelFrame) error {
	frame.input.Prompt = redactPII(frame.input.Prompt)
	frame.input.Memory = redactPII(frame.input.Memory)
	frame.input.Summary = redactPII(frame.input.Summary)
	for i := range frame.input.ActiveSkills {
		frame.input.ActiveSkills[i].Content = redactPII(frame.input.ActiveSkills[i].Content)
	}
	for i := range frame.input.Knowledge {
		frame.input.Knowledge[i].Text = redactPII(frame.input.Knowledge[i].Text)
	}
	for i := range frame.input.Results {
		frame.input.Results[i].Output = redactPII(frame.input.Results[i].Output)
		frame.input.Results[i].Error = redactPII(frame.input.Results[i].Error)
	}
	return nil
}

func (a *Agent) piiAfterTool(frame *toolFrame) {
	frame.result.Output = redactPII(frame.result.Output)
	frame.result.Error = redactPII(frame.result.Error)
}

func (a *Agent) acquireSandbox(frame *runFrame) error {
	lease, err := a.services.Sandbox.Acquire(frame.ctx, frame.task.ID, frame.trusted.Environment)
	if err != nil {
		return fmt.Errorf("sandbox acquisition failed: %w", err)
	}
	if lease == nil {
		return errors.New("sandbox provider returned no lease")
	}
	ctx := lease.Context(frame.ctx)
	if ctx == nil {
		_ = lease.Close()
		return errors.New("sandbox provider returned no context")
	}
	frame.sandbox = lease
	frame.ctx = ctx
	frame.task.Record("sandbox_acquired", "Execution sandbox acquired")
	if err := a.store.Save(frame.task); err != nil {
		return errors.Join(err, lease.Close())
	}
	return nil
}

func (a *Agent) releaseSandbox(frame *runFrame) error {
	if frame.sandbox == nil {
		return nil
	}
	err := frame.sandbox.Close()
	if err != nil {
		frame.task.Record("sandbox_release_failed", "Execution sandbox release failed")
	} else {
		frame.task.Record("sandbox_released", "Execution sandbox released")
	}
	return errors.Join(err, a.store.Save(frame.task))
}

func (a *Agent) memoryContext(frame *modelFrame) error {
	value, err := a.services.Memory.Load(frame.run.ctx, frame.run.trusted.UserID, frame.run.trusted.Environment)
	if err != nil {
		return fmt.Errorf("memory load failed: %w", err)
	}
	frame.input.Memory = bounded(sanitizeExternal(value), 4096)
	return nil
}

func (a *Agent) memoryCommit(frame *runFrame) error {
	if frame.task.Status != domain.Succeeded || strings.TrimSpace(frame.task.Answer) == "" {
		return nil
	}
	value := strings.NewReplacer("\r", " ", "\n", " ").Replace(bounded(sanitizeExternal(frame.task.Answer), 4096))
	if a.services.RedactPII {
		value = redactPII(value)
	}
	if err := a.services.Memory.Save(frame.ctx, frame.trusted.UserID, frame.trusted.Environment, value); err != nil {
		frame.task.Record("memory_write_failed", "Memory update failed")
		return errors.Join(fmt.Errorf("memory save failed: %w", err), a.store.Save(frame.task))
	}
	frame.task.Record("memory_updated", "Memory updated")
	return a.store.Save(frame.task)
}

func (a *Agent) externalGuardrail(frame *toolFrame) error {
	if err := a.services.Guardrail.Authorize(frame.run.ctx, frame.run.trusted, frame.call); err != nil {
		return fmt.Errorf("external policy denied tool: %w", err)
	}
	return nil
}

func (a *Agent) readBeforeWrite(frame *toolFrame) error {
	if !frame.tool.Change {
		return nil
	}
	for _, action := range frame.run.task.Actions {
		tool, exists := a.tools[action.Name]
		if exists && !tool.Change && action.Target == frame.call.Target && action.State == "verified" {
			return nil
		}
	}
	return errors.New("write requires a verified read of the target in this task")
}

func (a *Agent) artifactResolution(frame *toolFrame) error {
	resolved, err := a.services.ArtifactResolver.Resolve(frame.run.ctx, frame.run.trusted, frame.call)
	if err != nil {
		return fmt.Errorf("artifact resolution failed: %w", err)
	}
	if len(resolved) == 0 || len(resolved) > a.limits.MaxContextBytes {
		return errors.New("resolved tool arguments have invalid size")
	}
	check := *frame
	check.call.Arguments = resolved
	if err := a.toolArgumentValidation(&check); err != nil {
		return fmt.Errorf("resolved tool arguments invalid: %w", err)
	}
	if !frame.tool.InScope(frame.run.trusted, check.call) {
		return errors.New("resolved tool arguments outside authorized scope")
	}
	frame.resolvedCall = check.call
	return nil
}

func (a *Agent) artifactCapture(frame *toolFrame) {
	if frame.err != nil {
		return
	}
	if len(frame.result.Artifacts) > 8 {
		frame.result.Artifacts = nil
		frame.err = errors.New("tool returned too many artifacts")
		return
	}
	for _, artifact := range frame.result.Artifacts {
		if !artifactIDPattern.MatchString(artifact.ID) || artifact.Size < 0 || artifact.Size > 64<<20 ||
			len(artifact.MediaType) > 128 || !strings.Contains(artifact.MediaType, "/") {
			frame.result.Artifacts = nil
			frame.err = errors.New("tool returned invalid artifact metadata")
			return
		}
	}
}

func (a *Agent) modelErrorHandling(frame *modelFrame, cause error) error {
	message := bounded(sanitizeExternal(cause.Error()), 1024)
	frame.run.task.Record("model_error", "Model call failed")
	if err := a.store.Save(frame.run.task); err != nil {
		return errors.Join(errors.New(message), err)
	}
	return errors.New(message)
}

func (a *Agent) modelLengthFinishReason(frame *modelFrame) error {
	if frame.output.FinishReason != "length" {
		return nil
	}
	frame.output.Plan = nil
	frame.run.task.Record("model_truncated", "Model output was truncated")
	if err := a.store.Save(frame.run.task); err != nil {
		return err
	}
	return errors.New("model response was truncated")
}

func (a *Agent) safetyFinishReason(frame *modelFrame) error {
	switch frame.output.FinishReason {
	case "safety", "content_filter", "refusal":
		frame.output.Plan = nil
		frame.run.task.Record("model_safety_stop", "Model stopped for safety")
		if err := a.store.Save(frame.run.task); err != nil {
			return err
		}
		return errors.New("model stopped for safety")
	default:
		return nil
	}
}
