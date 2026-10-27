package agent

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"server-greate/internal/domain"
)

type Store interface {
	Save(domain.Task) error
	Load(string) (domain.Task, error)
	List() ([]domain.Task, error)
}

type Model interface {
	Generate(context.Context, ModelInput) (ModelOutput, error)
}

type ModelInput struct {
	Conversation         []ChatMessage
	Phase                string
	Prompt               string
	PromptSource         string
	Environment          string
	CurrentTime          time.Time
	AvailableTools       []string
	AvailableToolSchemas map[string]map[string]ArgField
	Results              []ToolResult
	Durable              DurableContext
	Memory               string
	Knowledge            []KnowledgeExcerpt
	Summary              string
	SystemMessages       []string
	SystemMessage        string
	ActiveSkills         []Skill
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type DurableContext struct {
	Plan     *domain.Plan
	Approval *domain.Approval
	Actions  []domain.Action
}

type ModelOutput struct {
	Plan          *domain.Plan
	Answer        string
	Clarification string
	Tokens        int
	CostMicros    int64
	FinishReason  string
}

// OutputContract validates a final answer and supplies guidance for a bounded repair attempt.
type OutputContract struct {
	Name     string
	Validate func(string) error
}

type ToolResult struct {
	Name      string
	Target    string
	Output    string
	Error     string
	ErrorKind string
	Untrusted bool
	Artifacts []ArtifactRef
}

type ArtifactRef struct {
	ID        string `json:"id"`
	MediaType string `json:"media_type"`
	Size      int64  `json:"size"`
}

type Limits struct {
	RunTimeout         time.Duration
	ToolTimeout        time.Duration
	MaxModelAttempts   int
	MaxOutputBytes     int
	MaxContextBytes    int
	MaxConcurrentTools int
}

func DefaultLimits() Limits {
	return Limits{RunTimeout: 2 * time.Minute, ToolTimeout: 30 * time.Second,
		MaxModelAttempts: 3, MaxOutputBytes: 16 << 10,
		MaxContextBytes: 32 << 10, MaxConcurrentTools: 4}
}

type Agent struct {
	store     Store
	model     Model
	tools     map[string]Tool
	limits    Limits
	mu        sync.Mutex // serializes idempotent task creation
	taskLocks sync.Map
	pipeline  *Pipeline
	toolSlots chan struct{}
	services  Services
}

func New(store Store, model Model, tools []Tool, limits Limits) (*Agent, error) {
	return NewWithServices(store, model, tools, limits, Services{})
}

func NewWithServices(store Store, model Model, tools []Tool, limits Limits, services Services) (*Agent, error) {
	if store == nil || model == nil {
		return nil, errors.New("store and model are required")
	}
	if limits.RunTimeout <= 0 || limits.ToolTimeout <= 0 || limits.MaxModelAttempts <= 0 || limits.MaxOutputBytes <= 0 || limits.MaxContextBytes <= 0 || limits.MaxConcurrentTools <= 0 {
		return nil, errors.New("invalid limits")
	}
	extensionNames := make(map[string]bool)
	for _, ext := range append(append([]Extension(nil), services.CustomExtensions...), services.ConfiguredExtensions...) {
		if !validExtensionName(ext.Name) || (ext.BeforeModel == nil && ext.AfterModel == nil && ext.BeforeTool == nil) {
			return nil, errors.New("extension requires a valid name and at least one hook")
		}
		if extensionNames[ext.Name] {
			return nil, errors.New("duplicate extension name")
		}
		extensionNames[ext.Name] = true
	}
	a := &Agent{store: store, model: model, tools: make(map[string]Tool), limits: limits,
		toolSlots: make(chan struct{}, limits.MaxConcurrentTools), services: services}
	for _, tool := range tools {
		if err := tool.ValidateSpec(); err != nil {
			return nil, err
		}
		if _, exists := a.tools[tool.Name]; exists {
			return nil, fmt.Errorf("duplicate tool: %s", tool.Name)
		}
		a.tools[tool.Name] = tool
	}
	a.pipeline = newPipeline(a)
	if err := a.pipeline.ValidateOrder(); err != nil {
		return nil, err
	}
	return a, nil
}

// MaxPromptBytes accommodates 4000 Unicode code points without changing runtime context budgets.
const MaxPromptBytes = 16 << 10

func (a *Agent) Create(ctx domain.TrustedContext, prompt, idempotencyKey string) (domain.Task, error) {
	if err := validateTrusted(ctx); err != nil {
		return domain.Task{}, err
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || len(prompt) > MaxPromptBytes {
		return domain.Task{}, errors.New("prompt must contain 1 to 16384 bytes")
	}
	if len(idempotencyKey) > 128 {
		return domain.Task{}, errors.New("idempotency key is too long")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var id [16]byte
	if idempotencyKey != "" {
		h := sha256.Sum256([]byte(ctx.UserID + "\x00" + ctx.Environment + "\x00" + idempotencyKey))
		copy(id[:], h[:16])
		if old, err := a.store.Load(hex.EncodeToString(id[:])); err == nil {
			if old.Prompt != prompt {
				return domain.Task{}, errors.New("idempotency key reused with different prompt")
			}
			return old, nil
		} else if !os.IsNotExist(err) {
			return domain.Task{}, err
		}
	} else if _, err := rand.Read(id[:]); err != nil {
		return domain.Task{}, err
	}
	now := time.Now().UTC()
	t := domain.Task{ID: hex.EncodeToString(id[:]), UserID: ctx.UserID, Environment: ctx.Environment,
		Prompt: prompt, Status: domain.Created, CreatedAt: now, UpdatedAt: now}
	t.Record("created", "Task created")
	return t, a.store.Save(t)
}

func (a *Agent) Get(ctx domain.TrustedContext, id string) (domain.Task, error) {
	if err := validateTrusted(ctx); err != nil {
		return domain.Task{}, err
	}
	t, err := a.store.Load(id)
	if err != nil {
		return t, err
	}
	if t.UserID != ctx.UserID || t.Environment != ctx.Environment {
		return domain.Task{}, errors.New("task not found")
	}
	return t, nil
}

func (a *Agent) Run(parent context.Context, trusted domain.TrustedContext, id string) (runErr error) {
	return a.RunWithContract(parent, trusted, id, OutputContract{})
}

// RunWithContract executes a task with a caller-selected final answer format.
func (a *Agent) RunWithContract(parent context.Context, trusted domain.TrustedContext, id string, contract OutputContract) (runErr error) {
	if (contract.Name == "") != (contract.Validate == nil) {
		return errors.New("output contract requires both name and validator")
	}
	lock := a.taskLock(id)
	lock.Lock()
	defer lock.Unlock()
	run := &runFrame{ctx: parent, trusted: trusted, taskID: id, contract: contract}
	if err := a.pipeline.BeforeRun(run); err != nil {
		if run.cancel != nil {
			run.cancel()
		}
		return err
	}
	defer run.cancel()
	defer func() { runErr = errors.Join(runErr, a.pipeline.AfterRun(run)) }()
	if run.task.Status == domain.Created {
		if err := a.transition(&run.task, domain.Planning, "Preparing plan"); err != nil {
			return err
		}
		out, err := a.callModel(run, "plan", nil)
		if err != nil {
			return a.fail(&run.task, err)
		}
		if out.Clarification != "" {
			run.task.Answer = out.Clarification
			return a.transition(&run.task, domain.NeedsInput, "Clarification required")
		}
		if out.Plan != nil {
			if err := out.Plan.Seal(run.task.Environment); err != nil {
				return a.fail(&run.task, err)
			}
			run.task.Plan = out.Plan
		} else {
			run.task.Plan = &domain.Plan{Summary: "No actions", Calls: []domain.ToolCall{}}
			if err := run.task.Plan.Seal(run.task.Environment); err != nil {
				return a.fail(&run.task, err)
			}
		}
		if out.Answer != "" {
			run.task.Answer = out.Answer
		}
		if err := a.store.Save(run.task); err != nil {
			return err
		}
		if a.requiresApproval(run.task.Plan) {
			return a.transition(&run.task, domain.AwaitingApproval, "Plan requires approval")
		}
		if err := a.transition(&run.task, domain.Running, "Running plan"); err != nil {
			return err
		}
	}
	if run.task.Status == domain.AwaitingApproval {
		if !validApproval(run.task) {
			return nil
		}
		if err := a.transition(&run.task, domain.Running, "Approved plan running"); err != nil {
			return err
		}
	}
	if run.task.Status != domain.Running {
		return nil
	}
	results := make([]ToolResult, 0, len(run.task.Plan.Calls))
	for index, call := range run.task.Plan.Calls {
		result, runErr := a.callTool(run, index, call)
		results = append(results, result)
		if runErr != nil {
			if classifyToolError(runErr) == ToolNeedsInput {
				run.task.Answer = "Additional input is required before this task can continue."
				return a.transition(&run.task, domain.NeedsInput, "Tool requires clarification")
			}
			return a.fail(&run.task, runErr)
		}
	}
	if err := a.transition(&run.task, domain.Verifying, "Verifying results"); err != nil {
		return err
	}
	if len(results) > 0 {
		out, err := a.callModel(run, "report", results)
		if err != nil {
			return a.fail(&run.task, err)
		}
		if out.Clarification != "" {
			run.task.Answer = out.Clarification
			return a.transition(&run.task, domain.NeedsInput, "Clarification required")
		}
		if out.Answer != "" {
			run.task.Answer = out.Answer
		}
	}
	if strings.TrimSpace(run.task.Answer) == "" {
		run.task.Answer = "Task completed; no model summary was returned."
	}
	return a.transition(&run.task, domain.Succeeded, "Task completed")
}

func (a *Agent) Approve(ctx domain.TrustedContext, id, digest string) error {
	lock := a.taskLock(id)
	lock.Lock()
	defer lock.Unlock()
	t, err := a.Get(ctx, id)
	if err != nil {
		return err
	}
	if t.Status != domain.AwaitingApproval || t.Plan == nil || t.Plan.Digest != digest {
		return errors.New("plan is not awaiting this approval")
	}
	t.Approval = &domain.Approval{UserID: ctx.UserID, Environment: ctx.Environment, PlanDigest: digest, At: time.Now().UTC()}
	t.Record("approval", "Plan approved")
	return a.store.Save(t)
}

// PromoteTool exposes a deferred tool to one task before planning begins.
func (a *Agent) PromoteTool(ctx domain.TrustedContext, id, name string) error {
	lock := a.taskLock(id)
	lock.Lock()
	defer lock.Unlock()
	t, err := a.Get(ctx, id)
	if err != nil {
		return err
	}
	tool, ok := a.tools[name]
	if t.Status != domain.Created || !ok || !tool.Deferred || !ctx.AllowedTools[name] ||
		(tool.Change && !ctx.Permissions[tool.Permission]) {
		return errors.New("deferred tool cannot be promoted for this task")
	}
	if slices.Contains(t.PromotedTools, name) {
		return nil
	}
	t.PromotedTools = append(t.PromotedTools, name)
	t.Record("tool_promoted", "Deferred tool promoted: "+name)
	return a.store.Save(t)
}

// ActivateSkill binds a catalog skill and its tool policy to an unstarted task.
func (a *Agent) ActivateSkill(parent context.Context, ctx domain.TrustedContext, id, name string) error {
	if parent == nil {
		return errors.New("skill activation context is required")
	}
	if a.services.Skills == nil {
		return errors.New("skill catalog is not configured")
	}
	lock := a.taskLock(id)
	lock.Lock()
	defer lock.Unlock()
	t, err := a.Get(ctx, id)
	if err != nil {
		return err
	}
	if t.Status != domain.Created || !validSkillName(name) || len(t.ActiveSkills) >= 8 {
		return errors.New("skill cannot be activated for this task")
	}
	if slices.Contains(t.ActiveSkills, name) {
		return nil
	}
	skill, err := a.services.Skills.Load(parent, name)
	if err != nil {
		return err
	}
	if skill.Name != name || len(skill.Content) > 8192 {
		return errors.New("invalid skill catalog entry")
	}
	for _, toolName := range skill.AllowedTools {
		if _, exists := a.tools[toolName]; !exists {
			return errors.New("skill policy references an unknown tool")
		}
	}
	t.ActiveSkills = append(t.ActiveSkills, name)
	for _, toolName := range skill.AllowedTools {
		if !slices.Contains(t.SkillTools, toolName) {
			t.SkillTools = append(t.SkillTools, toolName)
		}
	}
	t.Record("skill_activated", "Skill activated: "+name)
	return a.store.Save(t)
}

func (a *Agent) RecoverInterrupted() error {
	tasks, err := a.store.List()
	if err != nil {
		return err
	}
	for _, t := range tasks {
		if t.Status == domain.Created || t.Status == domain.Running || t.Status == domain.Verifying || t.Status == domain.Planning {
			t.Error = "process interrupted; action outcome may be unknown"
			if err := a.transition(&t, domain.Failed, "Task interrupted"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *Agent) taskLock(id string) *sync.Mutex {
	value, _ := a.taskLocks.LoadOrStore(id, &sync.Mutex{})
	return value.(*sync.Mutex)
}

func (a *Agent) transition(t *domain.Task, next domain.Status, message string) error {
	if err := t.Transition(next, message); err != nil {
		return err
	}
	return a.store.Save(*t)
}

func (a *Agent) fail(t *domain.Task, cause error) error {
	t.Error = bounded(sanitizeExternal(cause.Error()), 1024)
	if err := a.transition(t, domain.Failed, "Task failed"); err != nil {
		return err
	}
	return cause
}

func validateTrusted(ctx domain.TrustedContext) error {
	if ctx.UserID == "" || ctx.Environment == "" {
		return errors.New("trusted identity and environment required")
	}
	return nil
}

func validApproval(t domain.Task) bool {
	return t.Approval != nil && t.Plan != nil && t.Approval.PlanDigest == t.Plan.Digest && t.Approval.Environment == t.Environment && t.Approval.UserID == t.UserID
}

func (a *Agent) requiresApproval(plan *domain.Plan) bool {
	for _, call := range plan.Calls {
		if tool, ok := a.tools[call.Name]; !ok || tool.Change {
			return true
		}
	}
	return false
}
