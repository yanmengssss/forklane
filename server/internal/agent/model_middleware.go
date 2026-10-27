package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"server-greate/internal/domain"
)

var errEmptyModelResponse = errors.New("model returned an empty response")

func (a *Agent) inputSanitization(frame *modelFrame) error {
	// External text is carried only in data fields, never in trusted context.
	frame.input.Prompt = bounded(sanitizeExternal(frame.input.Prompt), 8192)
	frame.input.PromptSource = "untrusted_user_input"
	for i := range frame.input.Results {
		frame.input.Results[i].Output = bounded(sanitizeExternal(frame.input.Results[i].Output), a.limits.MaxOutputBytes)
		frame.input.Results[i].Error = bounded(sanitizeExternal(frame.input.Results[i].Error), 1024)
		frame.input.Results[i].Untrusted = true
	}
	return nil
}

func (a *Agent) dynamicContext(frame *modelFrame) error {
	frame.input.Environment = frame.run.trusted.Environment
	frame.input.CurrentTime = time.Now().UTC()
	return nil
}

func (a *Agent) toolVisibility(frame *modelFrame) error {
	visible := make([]string, 0, len(a.tools))
	schemas := make(map[string]map[string]ArgField)
	for name, tool := range a.tools {
		if frame.run.trusted.AllowedTools[name] && (!tool.Change || frame.run.trusted.Permissions[tool.Permission]) {
			visible = append(visible, name)
			fields := make(map[string]ArgField, len(tool.Schema))
			for key, field := range tool.Schema {
				fields[key] = field
			}
			schemas[name] = fields
		}
	}
	sort.Strings(visible)
	frame.input.AvailableTools = visible
	frame.input.AvailableToolSchemas = schemas
	return nil
}

func (a *Agent) durableContext(frame *modelFrame) error {
	// Retain a separate copy of structured state. Text is compressed
	// deterministically; approval and action records are never summarized away.
	if frame.run.task.Plan != nil {
		b, err := json.Marshal(frame.run.task.Plan)
		if err != nil {
			return err
		}
		var plan domain.Plan
		if err := json.Unmarshal(b, &plan); err != nil {
			return err
		}
		frame.input.Durable.Plan = &plan
	}
	if frame.run.task.Approval != nil {
		copy := *frame.run.task.Approval
		frame.input.Durable.Approval = &copy
	}
	frame.input.Durable.Actions = append([]domain.Action(nil), frame.run.task.Actions...)
	for i := range frame.input.Durable.Actions {
		frame.input.Durable.Actions[i].Evidence = bounded(frame.input.Durable.Actions[i].Evidence, 512)
	}
	return nil
}

func (a *Agent) contextCompaction(frame *modelFrame) error {
	for {
		b, err := json.Marshal(frame.input)
		if err != nil {
			return err
		}
		if len(b) <= a.limits.MaxContextBytes {
			return nil
		}
		if len(frame.input.Prompt) > 0 {
			if len(frame.input.Prompt) < 32 {
				frame.input.Prompt = ""
			} else {
				frame.input.Prompt = bounded(halveText(frame.input.Prompt), 8192)
			}
			continue
		}
		longest := -1
		for i := range frame.input.Results {
			if longest < 0 || len(frame.input.Results[i].Output) > len(frame.input.Results[longest].Output) {
				longest = i
			}
		}
		if longest >= 0 && len(frame.input.Results[longest].Output) > 0 {
			value := frame.input.Results[longest].Output
			if len(value) < 32 {
				frame.input.Results[longest].Output = ""
			} else {
				frame.input.Results[longest].Output = bounded(halveText(value), a.limits.MaxOutputBytes)
			}
			continue
		}
		if len(frame.input.Knowledge) > 0 {
			frame.input.Knowledge = frame.input.Knowledge[:len(frame.input.Knowledge)-1]
			continue
		}
		if len(frame.input.Summary) > 0 {
			frame.input.Summary = bounded(halveText(frame.input.Summary), a.limits.MaxContextBytes)
			continue
		}
		return errors.New("structured context exceeds model context budget")
	}
}

func halveText(value string) string {
	cut := len(value) / 2
	for cut > 0 && !utf8.ValidString(value[:cut]) {
		cut--
	}
	return value[:cut]
}

func (a *Agent) tokenUsage(frame *modelFrame) error {
	out := frame.output
	t := &frame.run.task
	if out.Tokens < 0 || out.CostMicros < 0 {
		return errors.New("invalid model usage")
	}
	t.TokensUsed += out.Tokens
	t.CostMicros += out.CostMicros
	t.Record("model_usage", fmt.Sprintf("model call %d; tokens %d; cost_micros %d", t.ModelCalls, out.Tokens, out.CostMicros))
	if err := a.store.Save(*t); err != nil {
		return err
	}
	return nil
}

func (a *Agent) todo(frame *modelFrame) error {
	if frame.input.Phase != "plan" || frame.output.Plan == nil {
		return nil
	}
	todos := make([]domain.Todo, len(frame.output.Plan.Calls))
	for i, call := range frame.output.Plan.Calls {
		todos[i] = domain.Todo{ActionIndex: i, Name: call.Name, Target: call.Target, State: "pending"}
	}
	frame.run.task.Todos = todos
	frame.run.task.Record("todo_updated", fmt.Sprintf("Plan contains %d actions", len(todos)))
	return a.store.Save(frame.run.task)
}

func (a *Agent) title(frame *modelFrame) error {
	if frame.run.task.Title != "" {
		return nil
	}
	title := strings.Join(strings.Fields(sanitizeExternal(frame.run.task.Prompt)), " ")
	frame.run.task.Title = bounded(title, 80)
	return a.store.Save(frame.run.task)
}

func (a *Agent) loopDetection(frame *modelFrame) error {
	if frame.output.Plan == nil {
		return nil
	}
	planBytes, err := json.Marshal(frame.output.Plan)
	if err != nil {
		return err
	}
	if len(planBytes) > a.limits.MaxContextBytes {
		return errors.New("plan exceeds model context budget")
	}
	t := &frame.run.task
	if t.LoopCounts == nil {
		t.LoopCounts = make(map[string]int)
	}
	for _, call := range frame.output.Plan.Calls {
		b, err := json.Marshal(call)
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		key := hex.EncodeToString(h[:])
		t.LoopCounts[key]++
		if t.LoopCounts[key] > 1 {
			t.Record("loop_detected", "Repeated tool call stopped")
			if err := a.store.Save(*t); err != nil {
				return err
			}
			return errors.New("repeated tool call without progress")
		}
	}
	return a.store.Save(*t)
}

func (a *Agent) terminalResponse(frame *modelFrame) error {
	frame.output.Answer = bounded(frame.output.Answer, a.limits.MaxOutputBytes)
	if frame.input.Phase == "report" && frame.output.Plan != nil {
		return errors.New("model requested new actions during final report")
	}
	if frame.output.Plan == nil && strings.TrimSpace(frame.output.Answer) == "" && strings.TrimSpace(frame.output.Clarification) == "" {
		if frame.attempt == 0 {
			frame.run.task.Record("empty_model_response", "Retrying empty model response once")
			if err := a.store.Save(frame.run.task); err != nil {
				return err
			}
			return errEmptyModelResponse
		}
		return errEmptyModelResponse
	}
	return nil
}

func (a *Agent) clarification(frame *modelFrame) error {
	frame.output.Clarification = strings.TrimSpace(frame.output.Clarification)
	if frame.output.Clarification == "" {
		return nil
	}
	frame.output.Clarification = bounded(frame.output.Clarification, 2048)
	frame.output.Plan = nil
	frame.run.task.Record("clarification", "Model requested additional input")
	return a.store.Save(frame.run.task)
}
