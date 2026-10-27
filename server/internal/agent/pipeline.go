package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"server-greate/internal/domain"
)

type runFrame struct {
	ctx      context.Context
	cancel   context.CancelFunc
	trusted  domain.TrustedContext
	taskID   string
	task     domain.Task
	sandbox  SandboxLease
	contract OutputContract
}

type modelFrame struct {
	run     *runFrame
	input   ModelInput
	output  ModelOutput
	attempt int
}

type toolFrame struct {
	run          *runFrame
	index        int
	call         domain.ToolCall
	resolvedCall domain.ToolCall
	tool         Tool
	result       ToolResult
	actionID     string
	err          error
	unknown      bool
}

type middlewareStep struct {
	name        string
	beforeRun   func(*runFrame) error
	afterRun    func(*runFrame) error
	beforeModel func(*modelFrame) error
	afterModel  func(*modelFrame) error
	modelError  func(*modelFrame, error) error
	beforeTool  func(*toolFrame) error
	invokeTool  func(*toolFrame)
	afterTool   func(*toolFrame)
	startTool   func(*toolFrame) error
	finishTool  func(*toolFrame) error
	onToolError func(*toolFrame)
}

// Pipeline fixes the hook order independently of the HTTP framework.
type Pipeline struct {
	steps    []middlewareStep
	expected []string
}

var middlewareOrder = []string{
	"TrustedContext", "TaskState", "DanglingToolCall", "RunDeadline", "Sandbox", "InputSanitization", "KnowledgeScope",
	"DynamicContext", "SkillActivation", "Memory", "ToolVisibility", "SkillToolPolicy", "DeferredToolFilter", "DurableContext", "Summarization", "SystemMessageCoalescing", "ContextCompaction", "TokenUsage", "ModelLengthFinishReason", "SafetyFinishReason",
	"LLMErrorHandling", "LoopDetection", "Todo", "Title", "ToolArgumentValidation", "ToolAuthorization", "ExternalGuardrail", "ReadBeforeWrite", "ArtifactResolution", "ToolIdempotency",
	"ToolTimeout", "ToolOutputBudget", "ToolResultSanitization", "PiiRedaction", "ArtifactCapture", "ToolAuditReceipt", "ToolProgress",
	"ToolErrorHandling", "TerminalResponse", "Clarification",
}

func (p *Pipeline) Names() []string {
	names := make([]string, len(p.steps))
	for i, step := range p.steps {
		names[i] = step.name
	}
	return names
}

func (p *Pipeline) ValidateOrder() error {
	if !slices.Equal(p.Names(), p.expected) {
		return errors.New("agent middleware order differs from design contract")
	}
	for _, step := range p.steps {
		if step.beforeRun == nil && step.afterRun == nil && step.beforeModel == nil && step.afterModel == nil && step.modelError == nil && step.beforeTool == nil &&
			step.invokeTool == nil && step.afterTool == nil && step.startTool == nil && step.finishTool == nil && step.onToolError == nil {
			return fmt.Errorf("middleware %s has no behavior", step.name)
		}
	}
	return nil
}

func (a *Agent) MiddlewareNames() []string { return a.pipeline.Names() }

func CheckDefaultMiddlewareOrder() error {
	return newPipeline(&Agent{}).ValidateOrder()
}

func newPipeline(a *Agent) *Pipeline {
	steps := []middlewareStep{
		{name: "TrustedContext", beforeRun: a.trustedContext},
		{name: "TaskState", beforeRun: a.taskState},
		{name: "DanglingToolCall", beforeRun: a.danglingToolCall},
		{name: "RunDeadline", beforeRun: a.runDeadline},
		{name: "Sandbox", beforeRun: a.acquireSandbox, afterRun: a.releaseSandbox},
		{name: "InputSanitization", beforeModel: a.inputSanitization},
		{name: "KnowledgeScope", beforeModel: a.knowledgeScope},
		{name: "DynamicContext", beforeModel: a.dynamicContext},
		{name: "SkillActivation", beforeModel: a.skillActivation},
		{name: "Memory", beforeModel: a.memoryContext, afterRun: a.memoryCommit},
		{name: "ToolVisibility", beforeModel: a.toolVisibility},
		{name: "SkillToolPolicy", beforeModel: a.skillToolPolicy, beforeTool: a.skillToolAuthorization},
		{name: "DeferredToolFilter", beforeModel: a.deferredToolFilter},
		{name: "DurableContext", beforeModel: a.durableContext},
		{name: "Summarization", beforeModel: a.summarization},
		{name: "SystemMessageCoalescing", beforeModel: a.systemMessageCoalescing},
		{name: "ContextCompaction", beforeModel: a.contextCompaction},
		{name: "TokenUsage", afterModel: a.tokenUsage},
		{name: "ModelLengthFinishReason", afterModel: a.modelLengthFinishReason},
		{name: "SafetyFinishReason", afterModel: a.safetyFinishReason},
		{name: "LLMErrorHandling", modelError: a.modelErrorHandling},
		{name: "LoopDetection", afterModel: a.loopDetection},
		{name: "Todo", afterModel: a.todo},
		{name: "Title", afterModel: a.title},
		{name: "ToolArgumentValidation", beforeTool: a.toolArgumentValidation},
		{name: "ToolAuthorization", beforeTool: a.toolAuthorization},
		{name: "ExternalGuardrail", beforeTool: a.externalGuardrail},
		{name: "ReadBeforeWrite", beforeTool: a.readBeforeWrite},
		{name: "ArtifactResolution", beforeTool: a.artifactResolution},
		{name: "ToolIdempotency", beforeTool: a.toolIdempotency},
		{name: "ToolTimeout", invokeTool: a.toolTimeout},
		{name: "ToolOutputBudget", afterTool: a.toolOutputBudget},
		{name: "ToolResultSanitization", afterTool: a.toolResultSanitization},
		{name: "PiiRedaction", beforeModel: a.piiBeforeModel, afterTool: a.piiAfterTool},
		{name: "ArtifactCapture", afterTool: a.artifactCapture},
		{name: "ToolAuditReceipt", startTool: a.toolAuditStart, finishTool: a.toolAuditFinish},
		{name: "ToolProgress", startTool: a.toolProgressStart, finishTool: a.toolProgressFinish},
		{name: "ToolErrorHandling", onToolError: a.toolErrorHandling},
		{name: "TerminalResponse", afterModel: a.terminalResponse},
		{name: "Clarification", afterModel: a.clarification},
	}
	hasRichTool := false
	for _, tool := range a.tools {
		if tool.ExecuteRich != nil {
			hasRichTool = true
			break
		}
	}
	optional := map[string]bool{
		"Sandbox":            a.services.Sandbox != nil,
		"Memory":             a.services.Memory != nil,
		"ExternalGuardrail":  a.services.Guardrail != nil,
		"PiiRedaction":       a.services.RedactPII,
		"KnowledgeScope":     a.services.Knowledge != nil,
		"Summarization":      a.services.Summarizer != nil,
		"SkillActivation":    a.services.Skills != nil,
		"SkillToolPolicy":    a.services.Skills != nil,
		"ReadBeforeWrite":    a.services.RequireReadBeforeWrite,
		"ArtifactResolution": a.services.ArtifactResolver != nil,
		"ArtifactCapture":    hasRichTool,
	}
	filtered := make([]middlewareStep, 0, len(steps))
	expected := make([]string, 0, len(middlewareOrder))
	for _, step := range steps {
		if enabled, isOptional := optional[step.name]; !isOptional || enabled {
			filtered = append(filtered, step)
		}
		if step.name == "SafetyFinishReason" {
			filtered = append(filtered, extensionSteps("Custom", a.services.CustomExtensions)...)
			filtered = append(filtered, extensionSteps("Configured", a.services.ConfiguredExtensions)...)
		}
	}
	for _, name := range middlewareOrder {
		if enabled, isOptional := optional[name]; !isOptional || enabled {
			expected = append(expected, name)
		}
		if name == "SafetyFinishReason" {
			for _, ext := range a.services.CustomExtensions {
				expected = append(expected, "Custom/"+ext.Name)
			}
			for _, ext := range a.services.ConfiguredExtensions {
				expected = append(expected, "Configured/"+ext.Name)
			}
		}
	}
	return &Pipeline{steps: filtered, expected: expected}
}

func extensionSteps(prefix string, extensions []Extension) []middlewareStep {
	steps := make([]middlewareStep, 0, len(extensions))
	for _, ext := range extensions {
		ext := ext
		step := middlewareStep{name: prefix + "/" + ext.Name}
		if ext.BeforeModel != nil {
			step.beforeModel = func(frame *modelFrame) error {
				return ext.BeforeModel(frame.run.ctx, frame.input)
			}
		}
		if ext.AfterModel != nil {
			step.afterModel = func(frame *modelFrame) error {
				return ext.AfterModel(frame.run.ctx, frame.output)
			}
		}
		if ext.BeforeTool != nil {
			step.beforeTool = func(frame *toolFrame) error {
				return ext.BeforeTool(frame.run.ctx, frame.run.trusted, frame.call)
			}
		}
		steps = append(steps, step)
	}
	return steps
}

func (p *Pipeline) BeforeRun(frame *runFrame) error {
	for _, step := range p.steps {
		if step.beforeRun != nil {
			if err := step.beforeRun(frame); err != nil {
				return fmt.Errorf("%s: %w", step.name, err)
			}
		}
	}
	return nil
}

func (p *Pipeline) AfterRun(frame *runFrame) error {
	var result error
	for i := len(p.steps) - 1; i >= 0; i-- {
		step := p.steps[i]
		if step.afterRun != nil {
			result = errors.Join(result, step.afterRun(frame))
		}
	}
	return result
}

func (a *Agent) callModel(run *runFrame, phase string, results []ToolResult) (ModelOutput, error) {
	frame := &modelFrame{run: run, input: ModelInput{Phase: phase, Prompt: run.task.Prompt, Results: results}}
	for _, step := range a.pipeline.steps {
		if step.beforeModel != nil {
			if err := step.beforeModel(frame); err != nil {
				return ModelOutput{}, fmt.Errorf("%s: %w", step.name, err)
			}
		}
	}
	originalPrompt := frame.input.Prompt
	var lastErr error
	for attempt := 0; attempt < a.limits.MaxModelAttempts; attempt++ {
		frame.attempt = attempt
		run.task.ModelCalls++
		run.task.Record("model_attempt", fmt.Sprintf("Model call %d started", run.task.ModelCalls))
		if err := a.store.Save(run.task); err != nil {
			return ModelOutput{}, err
		}
		output, err := a.invokeModel(run.ctx, frame.input)
		if err != nil {
			retryable := isRetryableModelError(err)
			for _, step := range a.pipeline.steps {
				if step.modelError != nil {
					err = step.modelError(frame, err)
				}
			}
			if !retryable || attempt+1 >= a.limits.MaxModelAttempts || run.ctx.Err() != nil {
				return ModelOutput{}, err
			}
			lastErr = err
			if waitErr := waitModelRetry(run.ctx, attempt); waitErr != nil {
				return ModelOutput{}, waitErr
			}
			continue
		}
		if err := run.ctx.Err(); err != nil {
			return ModelOutput{}, err
		}
		frame.output = output
		retry := false
		for _, step := range a.pipeline.steps {
			if step.afterModel == nil {
				continue
			}
			if err := step.afterModel(frame); err != nil {
				if errors.Is(err, errEmptyModelResponse) && attempt+1 < a.limits.MaxModelAttempts {
					retry = true
					lastErr = err
					break
				}
				return ModelOutput{}, fmt.Errorf("%s: %w", step.name, err)
			}
		}
		if !retry {
			if frame.output.Plan == nil && frame.output.Clarification == "" && run.contract.Validate != nil {
				if validationErr := validateOutput(run.contract, frame.output.Answer); validationErr != nil {
					lastErr = validationErr
					run.task.Record("output_invalid", bounded(validationErr.Error(), 512))
					if err := a.store.Save(run.task); err != nil {
						return ModelOutput{}, err
					}
					if attempt+1 >= a.limits.MaxModelAttempts {
						return ModelOutput{}, validationErr
					}
					frame.input.Prompt = repairPrompt(originalPrompt, frame.output.Answer, validationErr)
					continue
				}
			}
			return frame.output, nil
		}
	}
	if lastErr != nil {
		return ModelOutput{}, lastErr
	}
	return ModelOutput{}, errors.New("model attempts exhausted")
}

func (a *Agent) invokeModel(ctx context.Context, input ModelInput) (output ModelOutput, err error) {
	defer func() {
		if recover() != nil {
			output = ModelOutput{}
			err = errors.New("model adapter panicked")
		}
	}()
	return a.model.Generate(ctx, input)
}

func (a *Agent) callTool(run *runFrame, index int, call domain.ToolCall) (ToolResult, error) {
	frame := &toolFrame{run: run, index: index, call: call, resolvedCall: call,
		result: ToolResult{Name: call.Name, Target: call.Target, Untrusted: true}}
	for _, step := range a.pipeline.steps {
		if step.beforeTool != nil {
			if err := step.beforeTool(frame); err != nil {
				frame.err = fmt.Errorf("%s: %w", step.name, err)
				for _, handler := range a.pipeline.steps {
					if handler.onToolError != nil {
						handler.onToolError(frame)
					}
				}
				frame.run.task.Record("tool_rejected", "Tool invocation rejected: "+step.name)
				if saveErr := a.store.Save(frame.run.task); saveErr != nil {
					return frame.result, saveErr
				}
				return frame.result, frame.err
			}
		}
	}
	for _, step := range a.pipeline.steps {
		if step.startTool != nil {
			if err := step.startTool(frame); err != nil {
				return frame.result, fmt.Errorf("%s: %w", step.name, err)
			}
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		for _, step := range a.pipeline.steps {
			if step.invokeTool != nil {
				step.invokeTool(frame)
			}
		}
		if frame.err == nil || frame.tool.Change || frame.unknown ||
			classifyToolError(frame.err) != ToolRetryable || attempt == 1 || run.ctx.Err() != nil {
			break
		}
		frame.run.task.Record("tool_retry", "Retrying read-only tool after retryable error: "+frame.tool.Name)
		if err := a.store.Save(frame.run.task); err != nil {
			return frame.result, err
		}
		frame.err = nil
		frame.result.Output = ""
		frame.result.Artifacts = nil
	}
	for _, step := range a.pipeline.steps {
		if step.afterTool != nil {
			step.afterTool(frame)
		}
	}
	if frame.err != nil {
		for _, step := range a.pipeline.steps {
			if step.onToolError != nil {
				step.onToolError(frame)
			}
		}
	}
	for _, step := range a.pipeline.steps {
		if step.finishTool != nil {
			if err := step.finishTool(frame); err != nil {
				return frame.result, fmt.Errorf("%s: %w", step.name, err)
			}
		}
	}
	return frame.result, frame.err
}
