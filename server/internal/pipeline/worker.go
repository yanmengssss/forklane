package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"io"
	"log"

	"server-greate/internal/agent"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/domain/workspace"
	"time"
)

type Queue interface {
	Claim(context.Context) (d.Job, error)
	Renew(context.Context, d.Job) error
	Complete(context.Context, d.Job, json.RawMessage, string, error) error
	RevisionStory(context.Context, d.Job) (json.RawMessage, error)
	RevisionStyle(context.Context, d.Job) (string, error)
	ChatHistory(context.Context, d.Job) ([]d.Message, error)
	RoleDeliverables(context.Context, d.Job) (map[string]json.RawMessage, error)
}
type SkillRouter interface {
	Route(context.Context, string, json.RawMessage) (string, error)
}
type StoreFactory func(context.Context, d.Job) agent.Store
type Worker struct {
	queue     Queue
	stores    StoreFactory
	model     agent.Model
	skills    agent.SkillCatalog
	router    SkillRouter
	slots     ExecutionSlots
	media     *MediaWork
	submitter MediaSubmitter
	tracer    trace.Tracer
}

type ImageGenerator interface {
	Generate(context.Context, string, string) ([]byte, error)
}
type VideoRenderer interface {
	RenderFrames(context.Context, []string, []int, []string, string) error
}
type MediaFiles interface {
	Open(context.Context, d.Job) (io.ReadSeekCloser, string, error)
	Save(context.Context, d.Job, []byte) (string, error)
}
type MediaJobs interface {
	Job(context.Context, string, string, string) (d.Job, error)
}
type MediaWork struct {
	Images ImageGenerator
	Videos VideoRenderer
	Files  MediaFiles
	Jobs   MediaJobs
}

type ExecutionSlots interface {
	Renew(context.Context, string, int64, string) error
	Release(context.Context, string, int64, string) error
}

type DispatchedQueue interface {
	ClaimDispatched(context.Context, string, int64) (d.Job, error)
}

// New assembles the service or worker with its explicit dependencies.
func New(queue Queue, stores StoreFactory, model agent.Model) *Worker {
	return &Worker{queue: queue, stores: stores, model: model}
}

// NewWithSkills assembles a worker with embedded skills and Jev routing for chat jobs.
func NewWithSkills(queue Queue, stores StoreFactory, model agent.Model, catalog agent.SkillCatalog, router SkillRouter) *Worker {
	return &Worker{queue: queue, stores: stores, model: model, skills: catalog, router: router}
}

// SetExecutionSlots attaches Redis capacity leases to MQ-driven executions.
func (w *Worker) SetExecutionSlots(slots ExecutionSlots) { w.slots = slots }

// SetMedia attaches image generation, video rendering and artifact storage to the worker.
func (w *Worker) SetMedia(media MediaWork) { w.media = &media }

// SetMediaSubmitter attaches the authorized queue submission service used by creative roles.
func (w *Worker) SetMediaSubmitter(submitter MediaSubmitter) { w.submitter = submitter }

// SetTracer attaches the configured job tracer without changing worker behavior when disabled.
func (w *Worker) SetTracer(tracer trace.Tracer) { w.tracer = tracer }

// Run polls the durable queue; process shutdown leaves unfinished leases recoverable.
func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		if recoverer, ok := w.queue.(interface {
			RecoverExpiredJob(context.Context) (d.Job, error)
		}); ok {
			_, recoveryErr := recoverer.RecoverExpiredJob(ctx)
			if recoveryErr != nil && !errors.Is(recoveryErr, d.ErrNotFound) {
				log.Printf("worker recovery failed: %v", recoveryErr)
			}
		}
		worked, e := w.RunOnce(ctx)
		if e != nil && !errors.Is(e, context.Canceled) {
			log.Printf("worker iteration failed: %v", e)
		}
		if worked {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// RunOnce executes one leased job and refuses writes after lease loss or cancellation.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	j, e := w.queue.Claim(ctx)
	if errors.Is(e, d.ErrNotFound) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	return true, w.runClaimed(ctx, j)
}

// RunDispatched claims an MQ notice only if its PostgreSQL dispatch epoch remains current.
func (w *Worker) RunDispatched(ctx context.Context, id string, epoch int64) error {
	queue, ok := w.queue.(DispatchedQueue)
	if !ok {
		return fmt.Errorf("queue does not support MQ dispatch")
	}
	j, err := queue.ClaimDispatched(ctx, id, epoch)
	if errors.Is(err, d.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if w.slots != nil {
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if releaseErr := w.slots.Release(releaseCtx, j.ID, j.Epoch, j.Owner); releaseErr != nil {
				log.Printf("capacity release failed: %v", releaseErr)
			}
		}()
	}
	err = w.runClaimed(ctx, j)
	if errors.Is(err, d.ErrLease) {
		return nil
	}
	return err
}

// runClaimed executes a leased job while renewing its PostgreSQL and Redis leases.
func (w *Worker) runClaimed(ctx context.Context, j d.Job) error {
	timeout := 2 * time.Minute
	if j.Kind == d.Chat {
		timeout = 21 * time.Minute
		var input d.SendInput
		if json.Unmarshal(j.Input, &input) == nil {
			var task struct {
				Task  string `json:"task"`
				Scope string `json:"scope"`
			}
			if json.Unmarshal(input.Context, &task) == nil && task.Task == "storyboard" && task.Scope == "all" {
				timeout = 75 * time.Minute
			}
		}
	}
	if j.Kind == d.Image {
		timeout = 10 * time.Minute
	}
	// Video renders synthesize narration cue-by-cue through Edge TTS before encoding,
	// so long nodes routinely need well over ten minutes.
	if j.Kind == d.Video {
		timeout = 25 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if w.tracer != nil {
		var span trace.Span
		runCtx, span = w.tracer.Start(runCtx, "worker.job", trace.WithAttributes(
			attribute.String("langfuse.observation.type", "agent"),
			attribute.String("langfuse.trace.name", "forklane."+string(j.Kind)),
			attribute.String("langfuse.trace.metadata.job_id", j.ID),
			attribute.String("langfuse.trace.metadata.project_id", j.ProjectID),
			attribute.Int64("job.epoch", j.Epoch),
		))
		defer span.End()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if w.queue.Renew(runCtx, j) != nil || w.slots != nil && w.slots.Renew(runCtx, j.ID, j.Epoch, j.Owner) != nil {
					cancel()
					return
				}
			}
		}
	}()
	result, reply, runErr := w.execute(runCtx, j)
	if runErr != nil {
		log.Printf("job %s (%s) failed: %v", j.ID, j.Kind, runErr)
	}
	if runErr != nil && w.tracer != nil {
		trace.SpanFromContext(runCtx).RecordError(runErr)
		trace.SpanFromContext(runCtx).SetAttributes(attribute.String("langfuse.observation.level", "ERROR"))
	}
	cancel()
	<-done
	if ctx.Err() != nil {
		return ctx.Err()
	}
	e := w.queue.Complete(ctx, j, result, reply, runErr)
	if e != nil {
		return e
	}
	return nil
}

// execute dispatches supported background job kinds without generating real media.
func (w *Worker) execute(ctx context.Context, j d.Job) (json.RawMessage, string, error) {
	switch j.Kind {
	case d.Chat:
		return w.chat(ctx, j)
	case d.Validate:
		raw, e := w.queue.RevisionStory(ctx, j)
		if e != nil {
			return nil, "", e
		}
		result, e := json.Marshal(map[string]any{"validation": wValidate(raw), "inputRevisionId": j.InputRevisionID})
		return result, "", e
	case d.Image, d.Video:
		return w.executeMedia(ctx, j)
	default:
		return nil, "", fmt.Errorf("unsupported job kind")
	}
}

// wValidate applies the shared story validation rules to a revision document.
func wValidate(raw json.RawMessage) workspace.Validation { return workspace.ValidateStory(raw) }

// chat uses the original Agent creation, middleware and model Run path with durable snapshots.
func (w *Worker) chat(ctx context.Context, j d.Job) (json.RawMessage, string, error) {
	if w.model == nil {
		return nil, "", d.Fail("legacy_chat_disabled", "内置聊天已停用，请通过 MCP 创作")
	}
	var in d.SendInput
	if e := json.Unmarshal(j.Input, &in); e != nil {
		return nil, "", e
	}
	var requestedTask struct {
		Task   string `json:"task"`
		Scope  string `json:"scope"`
		NodeID string `json:"nodeId"`
	}
	_ = json.Unmarshal(in.Context, &requestedTask)
	if requestedTask.Task == "storyboard" && requestedTask.Scope == "all" {
		return w.completeProjectStoryboard(ctx, j, in)
	}
	if requestedTask.Task == "video" {
		return w.completeVideoTask(ctx, j, in)
	}
	store := w.stores(ctx, j)
	style, e := w.queue.RevisionStyle(ctx, j)
	if e != nil {
		return nil, "", e
	}
	history, e := w.queue.ChatHistory(ctx, j)
	if e != nil {
		return nil, "", e
	}
	if requestedTask.Task == "storyboard-node" {
		history = nil
	}
	if w.router == nil {
		return nil, "", d.Fail("route_unavailable", "职责判断服务未配置")
	}
	routeCtx := ctx
	var routeSpan trace.Span
	if w.tracer != nil {
		routeCtx, routeSpan = w.tracer.Start(ctx, "jev.route", trace.WithAttributes(attribute.String("langfuse.observation.type", "span")))
	}
	var requested struct {
		Task string `json:"task"`
	}
	_ = json.Unmarshal(in.Context, &requested)
	role := ""
	if requested.Task == "storyboard" || requested.Task == "storyboard-node" {
		role = "storyboarding"
	} else if requested.Task == "video" {
		role = "video-production"
	} else if requested.Task == "assets" {
		role = "asset-generation"
	} else {
		role, e = w.router.Route(routeCtx, in.Content, in.Context)
	}
	if e != nil {
		if w.tracer != nil {
			routeSpan.RecordError(e)
			routeSpan.End()
		}
		log.Printf("Jev routing failed: %v", e)
		return nil, "", d.Fail("route_unavailable", "职责判断服务暂不可用，请重试")
	}
	if w.tracer != nil {
		routeSpan.SetAttributes(attribute.String("route.role", role))
		routeSpan.End()
		trace.SpanFromContext(ctx).SetAttributes(attribute.String("langfuse.trace.metadata.agent_role", role))
	}
	var memory ConversationMemory
	memoryChanged := false
	if requestedTask.Task != "storyboard-node" {
		var memoryErr error
		memory, memoryChanged, memoryErr = w.prepareConversationMemory(ctx, j, history)
		if memoryErr != nil {
			log.Printf("conversation memory update failed for job %s: %v", j.ID, memoryErr)
		}
	}
	model, e := w.chatModelWithMemory(ctx, j, in, role, history, memory)
	if e != nil {
		return nil, "", e
	}
	contract, instruction := chatOutputContract(role, in, j)
	if (role == "storyboarding" || role == "video-production") && contract.Validate != nil {
		var nodes map[string]json.RawMessage
		rawStory, storyErr := w.queue.RevisionStory(ctx, j)
		if storyErr != nil {
			return nil, "", storyErr
		}
		if storyErr = json.Unmarshal(rawStory, &nodes); storyErr != nil {
			return nil, "", storyErr
		}
		scope := scopedMediaRequest(in)
		instruction += mediaScopeInstruction(role, scope, nodes)
		baseValidate := contract.Validate
		contract.Validate = func(answer string) error {
			if err := baseValidate(answer); err != nil {
				return err
			}
			return validateMediaScope(answer, role, scope, nodes)
		}
	}
	if contextual, ok := model.(chatContextModel); ok && instruction != "" {
		contextual.messages = append(contextual.messages, agent.ChatMessage{Role: "system", Content: instruction})
		model = contextual
	}
	limits := agent.DefaultLimits()
	limits.RunTimeout = 20*time.Minute + 30*time.Second
	if contract.Name != "" && contract.Name != "scene-proposal" {
		limits.MaxOutputBytes = 96 << 10
		limits.MaxContextBytes = 128 << 10
	}
	a, e := agent.NewWithServices(store, model, nil, limits, agent.Services{Skills: w.skills})
	if e != nil {
		return nil, "", e
	}
	trusted := domain.TrustedContext{UserID: j.Owner, Environment: j.ProjectID, AllowedTools: map[string]bool{}, Permissions: map[string]bool{}}
	key := fmt.Sprintf("%s-%d", j.ID, j.Epoch)
	if requestedTask.Task == "storyboard-node" {
		key = fmt.Sprintf("%s-storyboard-%s", j.ID, requestedTask.NodeID)
	}
	task, e := a.Create(trusted, in.Content, key)
	if e != nil {
		return nil, "", e
	}
	if requestedTask.Task == "storyboard-node" && task.Status != domain.Created && task.Status != domain.Succeeded {
		task, e = a.Create(trusted, in.Content, fmt.Sprintf("%s-%d-storyboard-%s", j.ID, j.Epoch, requestedTask.NodeID))
		if e != nil {
			return nil, "", e
		}
	}
	if w.skills != nil && task.Status == domain.Created {
		if style == workspace.StyleLifeSimulation {
			if e = a.ActivateSkill(ctx, trusted, task.ID, "theme-life-simulation"); e != nil {
				return nil, "", e
			}
		}
		if e = a.ActivateSkill(ctx, trusted, task.ID, role); e != nil {
			return nil, "", e
		}
	}
	if contract.Name == "" || contract.Name == "story" {
		lastWrite := time.Time{}
		ctx = agent.WithTextProgress(ctx, func(answer string) {
			limit := 16 << 10
			if contract.Name == "story" {
				limit = 96 << 10
			}
			if len(answer) > limit || answer != "" && time.Since(lastWrite) < 250*time.Millisecond {
				return
			}
			current, loadErr := store.Load(task.ID)
			if loadErr != nil {
				return
			}
			current.Draft = answer
			if store.Save(current) == nil && answer != "" {
				lastWrite = time.Now()
			}
		})
	} else if contract.Name != "scene-proposal" {
		// Long structured deliverables use streaming transport without exposing partial JSON in chat.
		ctx = agent.WithTextProgress(ctx, func(string) {})
	}
	if task.Status != domain.Succeeded {
		if e = a.RunWithContract(ctx, trusted, task.ID, contract); e != nil {
			return nil, "", e
		}
	}
	task, e = store.Load(task.ID)
	if e != nil {
		return nil, "", e
	}
	provider, name := "unknown", ""
	if info, ok := w.model.(interface{ Metadata() (string, string) }); ok {
		provider, name = info.Metadata()
	}
	reply, proposal, story := parseChatResult(task.Answer, j, in)
	if story != nil {
		before, storyErr := w.queue.RevisionStory(ctx, j)
		if storyErr != nil {
			return nil, "", storyErr
		}
		if len(before) > 96<<10 {
			story = nil
			reply += "\n\n当前作品超出完整剧情上下文限制，画布没有更新。请缩小修改范围。"
		} else {
			story, storyErr = retainSceneAssets(before, story)
			if storyErr != nil {
				return nil, "", storyErr
			}
		}
	}
	activeRole, activeTheme := "", ""
	if w.skills != nil {
		activeRole, activeTheme = role, themeSkill(style)
	}
	var deliverable json.RawMessage
	if contract.Name != "" && contract.Name != "story" && contract.Name != "scene-proposal" {
		deliverable = json.RawMessage(task.Answer)
	}
	mediaJobs, submitErr := w.submitRoleMedia(ctx, j, role, deliverable)
	if submitErr != nil {
		return nil, "", submitErr
	}
	resultData := map[string]any{"provider": provider, "model": name, "agentTaskId": task.ID, "reply": reply, "proposal": proposal, "story": story, "deliverable": deliverable, "mediaJobs": mediaJobs, "inputRevisionId": j.InputRevisionID, "roleSkill": activeRole, "themeSkill": activeTheme}
	if memoryChanged {
		resultData["conversationMemory"] = memory
	}
	result, e := json.Marshal(resultData)
	return result, reply, e
}

// themeSkill resolves the current revision style to its matching skill name.
func themeSkill(style string) string {
	if style == workspace.StyleLifeSimulation {
		return "theme-life-simulation"
	}
	return ""
}
