package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
	w "server-greate/internal/domain/workspace"
	"server-greate/internal/pipeline"
	s "server-greate/internal/service/runtime"
	ws "server-greate/internal/service/workspace"
	"server-greate/skills"
	"strings"
	"testing"
)

type testModel struct{}

type testJevRoute struct{ role string }

type unavailableJevRoute struct{}

// Route returns the Jev decision selected by the integration test.
func (r testJevRoute) Route(context.Context, string, json.RawMessage) (string, error) {
	return r.role, nil
}

// Route simulates a Jev server failure without exposing its details to the user.
func (unavailableJevRoute) Route(context.Context, string, json.RawMessage) (string, error) {
	return "", errors.New("Jev HTTP status 502")
}

// routedTestWorker creates a chat worker with an explicit Jev test decision.
func routedTestWorker(repo *Runtime, model agent.Model, role string) *pipeline.Worker {
	return pipeline.NewWithSkills(repo, func(ctx context.Context, j d.Job) agent.Store { return repo.AgentStore(ctx, j) }, model, skills.Catalog{}, testJevRoute{role: role})
}

// TestJevFailureReportsRoutingError verifies pre-Agent failures remain actionable and safe.
func TestJevFailureReportsRoutingError(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.Send(ctx, owner, project.ID, conversation.ID, "jev-failure", d.SendInput{Content: "重写剧情"})
	if err != nil {
		t.Fatal(err)
	}
	worker := pipeline.NewWithSkills(repo, func(ctx context.Context, j d.Job) agent.Store { return repo.AgentStore(ctx, j) }, testModel{}, skills.Catalog{}, unavailableJevRoute{})
	if _, err = worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := svc.Job(ctx, owner, project.ID, sent.RunID)
	if err != nil || job.Status != d.Failed || job.Error != "职责判断服务暂不可用，请重试" {
		t.Fatalf("Jev failure state = %+v %v", job, err)
	}
	progress, err := svc.Progress(ctx, owner, project.ID, sent.RunID)
	if err != nil || progress.Failure != "职责判断服务暂不可用，请重试" || len(progress.Items) == 0 || progress.Items[len(progress.Items)-1].Label != "任务执行失败" {
		t.Fatalf("Jev failure progress = %+v %v", progress, err)
	}
}

// Generate returns a fixed test response without contacting an external provider.
func (testModel) Generate(_ context.Context, _ agent.ModelInput) (agent.ModelOutput, error) {
	return agent.ModelOutput{Answer: "Test response", Tokens: 1}, nil
}

// runtimeFixture creates an isolated PostgreSQL schema and authorized project for runtime tests.
func runtimeFixture(t *testing.T) (context.Context, *Runtime, *s.Service, *ws.Service, string, w.Project) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL required for PostgreSQL integration tests")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "runtime_test_" + s.ID()
	if _, e = admin.Exec(ctx, `CREATE SCHEMA `+schema); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { admin.Exec(ctx, `DROP SCHEMA `+schema+` CASCADE`); admin.Close() })
	config, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	for _, name := range []string{"001_projects.sql", "002_runtime.sql", "003_dispatch.sql", "004_conversation_checkpoints.sql", "005_conversation_memory.sql", "006_job_progress.sql", "007_asset_selections.sql", "008_art_asset_images.sql", "010_creative.sql", "011_timelines.sql"} {
		sql, e := os.ReadFile("../../../migrations/" + name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, string(sql)); e != nil {
			t.Fatal(e)
		}
	}
	projects := ws.New(NewProjects(pool))
	owner := "test-" + s.ID()
	p, e := projects.Create(ctx, owner, "", ws.CreateInput{Title: "Runtime test", Story: json.RawMessage(`{"start":{"ending":true}}`)})
	if e != nil {
		t.Fatal(e)
	}
	repo := NewRuntime(pool)
	svc := s.New(repo, func(ctx context.Context, owner, pid string) (string, error) {
		p, e := projects.Get(ctx, owner, pid)
		return p.RevisionID, e
	})
	return ctx, repo, svc, projects, owner, p
}

// TestRuntimeChatDurableIdempotencyAndAgent verifies idempotency, ownership and durable replies through the original Agent runtime.
func TestRuntimeChatDurableIdempotencyAndAgent(t *testing.T) {
	ctx, repo, svc, _, owner, p := runtimeFixture(t)
	c, e := svc.CreateConversation(ctx, owner, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, err := svc.Send(ctx, owner, p.ID, c.ID, "too-long", d.SendInput{Content: strings.Repeat("中", 4001)}); err == nil {
		t.Fatal("message over 4000 runes accepted")
	}
	input := d.SendInput{Content: "请帮我梳理剧情", Context: json.RawMessage(`{"nodeId":"start"}`)}
	sent, e := svc.Send(ctx, owner, p.ID, c.ID, "send-1", input)
	if e != nil {
		t.Fatal(e)
	}
	again, e := svc.Send(ctx, owner, p.ID, c.ID, "send-1", input)
	if e != nil || again.RunID != sent.RunID {
		t.Fatalf("idempotency: %v", e)
	}
	input.Content = "different"
	if _, e = svc.Send(ctx, owner, p.ID, c.ID, "send-1", input); e == nil {
		t.Fatal("different request replay accepted")
	}
	if _, e = svc.Messages(ctx, "intruder", p.ID, c.ID); e == nil {
		t.Fatal("ownership bypass")
	}
	worker := routedTestWorker(repo, testModel{}, "creative-partner")
	if worked, e := worker.RunOnce(ctx); e != nil || !worked {
		t.Fatalf("worker: %v", e)
	}
	job, e := svc.Job(ctx, owner, p.ID, sent.RunID)
	if e != nil || job.Status != d.Succeeded {
		t.Fatalf("job: %+v %v", job, e)
	}
	messages, e := svc.Messages(ctx, owner, p.ID, c.ID)
	if e != nil || len(messages) != 2 || messages[1].Role != "assistant" {
		t.Fatalf("messages: %+v %v", messages, e)
	}
	var result struct {
		AgentTaskID string `json:"agentTaskId"`
	}
	if e = json.Unmarshal(job.Result, &result); e != nil || result.AgentTaskID == "" {
		t.Fatal("missing real Agent task")
	}
	snapshot, e := repo.AgentStore(ctx, job).Load(result.AgentTaskID)
	if e != nil || string(snapshot.Status) != "succeeded" {
		t.Fatalf("Agent snapshot: %+v %v", snapshot, e)
	}
	if worked, e := worker.RunOnce(ctx); e != nil || worked {
		t.Fatalf("completed job reclaimed: %v", e)
	}
}

// TestRuntimeLeaseRecoveryCancellationAndValidation verifies lease fencing, recovery, cancellation and revision isolation.
func TestRuntimeLeaseRecoveryCancellationAndValidation(t *testing.T) {
	ctx, repo, svc, projects, owner, p := runtimeFixture(t)
	job, e := svc.Generate(ctx, owner, p.ID, "validate", d.GenerationInput{Mode: d.Validate, InputRevisionID: p.RevisionID})
	if e != nil {
		t.Fatal(e)
	}
	first, e := repo.Claim(ctx)
	if e != nil || first.ID != job.ID {
		t.Fatalf("claim: %v", e)
	}
	if _, e = repo.Claim(ctx); !errors.Is(e, d.ErrNotFound) {
		t.Fatalf("double claim: %v", e)
	}
	if _, e = repo.pool.Exec(ctx, `UPDATE fl_jobs SET lease_until=now()-interval '1 second' WHERE id=$1`, job.ID); e != nil {
		t.Fatal(e)
	}
	second, e := repo.Claim(ctx)
	if e != nil || second.Epoch <= first.Epoch {
		t.Fatalf("recovery: %v", e)
	}
	if e = repo.Complete(ctx, first, json.RawMessage(`{}`), "", nil); !errors.Is(e, d.ErrLease) {
		t.Fatalf("stale completion: %v", e)
	}
	if _, e = svc.Cancel(ctx, owner, p.ID, job.ID); e != nil {
		t.Fatal(e)
	}
	if e = repo.Complete(ctx, second, json.RawMessage(`{}`), "", nil); !errors.Is(e, d.ErrLease) {
		t.Fatalf("cancelled completion: %v", e)
	}
	if _, e = svc.Retry(ctx, owner, p.ID, job.ID); e != nil {
		t.Fatal(e)
	}
	title := "Edited while queued"
	p2, e := projects.Change(ctx, owner, p.ID, "edit", ws.ChangeInput{BaseRevisionID: p.RevisionID, Title: &title})
	if e != nil {
		t.Fatal(e)
	}
	worker := routedTestWorker(repo, testModel{}, "creative-partner")
	if _, e = worker.RunOnce(ctx); e != nil {
		t.Fatal(e)
	}
	done, e := svc.Job(ctx, owner, p.ID, job.ID)
	if e != nil || done.Status != d.Succeeded {
		t.Fatalf("completion: %+v %v", done, e)
	}
	var result struct {
		Validation      w.Validation `json:"validation"`
		InputRevisionID string       `json:"inputRevisionId"`
	}
	if e = json.Unmarshal(done.Result, &result); e != nil {
		t.Fatal(e)
	}
	if result.InputRevisionID != p.RevisionID || !result.Validation.Valid {
		t.Fatal("bad validation result")
	}
	latest, e := projects.Get(ctx, owner, p.ID)
	if e != nil || latest.RevisionID != p2.RevisionID {
		t.Fatal("validation overwrote edited project")
	}
}

// TestRuntimeReplayAfterEditDeletionAndValidation verifies replay and execution guards after project changes.
func TestRuntimeReplayAfterEditDeletionAndValidation(t *testing.T) {
	ctx, repo, svc, projects, owner, p := runtimeFixture(t)
	input := d.GenerationInput{Mode: d.Validate, InputRevisionID: p.RevisionID}
	job, e := svc.Generate(ctx, owner, p.ID, "validate", input)
	if e != nil {
		t.Fatal(e)
	}
	c, e := svc.CreateConversation(ctx, owner, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	msg := d.SendInput{Content: "讨论这个片段", Context: json.RawMessage(`{"nodeId":"start","title":"client supplied"}`)}
	sent, e := svc.Send(ctx, owner, p.ID, c.ID, "chat", msg)
	if e != nil {
		t.Fatal(e)
	}
	invalid := d.SendInput{Content: "wrong node", Context: json.RawMessage(`{"nodeId":"other-project-node"}`)}
	if _, e = svc.Send(ctx, owner, p.ID, c.ID, "wrong", invalid); e == nil {
		t.Fatal("unknown node accepted")
	}
	title := "Edited"
	if _, e = projects.Change(ctx, owner, p.ID, "edit", ws.ChangeInput{BaseRevisionID: p.RevisionID, Title: &title}); e != nil {
		t.Fatal(e)
	}
	replay, e := svc.Generate(ctx, owner, p.ID, "validate", input)
	if e != nil || replay.ID != job.ID {
		t.Fatalf("revision replay: %v", e)
	}
	again, e := svc.Send(ctx, owner, p.ID, c.ID, "chat", msg)
	if e != nil || again.RunID != sent.RunID {
		t.Fatalf("chat replay: %v", e)
	}
	worker := pipeline.New(repo, func(ctx context.Context, j d.Job) agent.Store { return repo.AgentStore(ctx, j) }, testModel{})
	if _, e = worker.RunOnce(ctx); e != nil {
		t.Fatal(e)
	}
	done, e := svc.Job(ctx, owner, p.ID, job.ID)
	if e != nil || done.Status != d.Succeeded {
		t.Fatalf("validate: %+v %v", done, e)
	}
	var result struct {
		Validation      w.Validation `json:"validation"`
		InputRevisionID string       `json:"inputRevisionId"`
	}
	if e = json.Unmarshal(done.Result, &result); e != nil || !result.Validation.Valid || result.InputRevisionID != p.RevisionID {
		t.Fatalf("invalid validation result: %+v %v", result, e)
	}
	if _, e = svc.Retry(ctx, owner, p.ID, job.ID); e == nil {
		t.Fatal("completed job retried")
	}
	events, e := projects.Events(ctx, owner, p.ID, 0, 100)
	if e != nil {
		t.Fatal(e)
	}
	observed := false
	for _, event := range events.Items {
		if event.Type == "job.succeeded" {
			observed = true
		}
	}
	if !observed {
		t.Fatal("job events absent from project feed")
	}
	running, e := repo.Claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = projects.Delete(ctx, owner, p.ID); e != nil {
		t.Fatal(e)
	}
	if e = repo.Renew(ctx, running); !errors.Is(e, d.ErrLease) {
		t.Fatalf("deleted project renewed: %v", e)
	}
	if e = repo.Complete(ctx, running, json.RawMessage(`{}`), "late reply", nil); !errors.Is(e, d.ErrLease) {
		t.Fatalf("deleted project completion: %v", e)
	}
	if _, e = svc.Messages(ctx, owner, p.ID, c.ID); e == nil {
		t.Fatal("deleted transcript readable")
	}
}
