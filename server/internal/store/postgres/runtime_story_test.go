package postgres

import (
	"context"
	"encoding/json"
	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/service/workspace"
	"testing"
)

type generatedStoryModel struct{}

type invalidStoryModel struct{ calls int }

// Generate returns an invalid graph for every bounded repair attempt.
func (m *invalidStoryModel) Generate(context.Context, agent.ModelInput) (agent.ModelOutput, error) {
	m.calls++
	return agent.ModelOutput{Answer: `{"reply":"已经完成","story":{"start":{"title":"空节点"}}}`, Tokens: 1}, nil
}

// TestInvalidGeneratedStoryDoesNotCommit checks that failed format repair preserves the project head.
func TestInvalidGeneratedStoryDoesNotCommit(t *testing.T) {
	ctx, repo, svc, projects, owner, initial := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, initial.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.Send(ctx, owner, initial.ID, conversation.ID, "invalid-story", d.SendInput{Content: "生成完整故事"})
	if err != nil {
		t.Fatal(err)
	}
	model := &invalidStoryModel{}
	worker := routedTestWorker(repo, model, "screenplay")
	if _, err = worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := svc.Job(ctx, owner, initial.ID, sent.RunID)
	if err != nil || job.Status != d.Failed || model.calls != agent.DefaultLimits().MaxModelAttempts {
		t.Fatalf("invalid graph should exhaust bounded retry: job=%+v calls=%d err=%v", job, model.calls, err)
	}
	current, err := projects.Get(ctx, owner, initial.ID)
	if err != nil || current.RevisionID != initial.RevisionID {
		t.Fatalf("invalid story changed project head: %+v %v", current, err)
	}
}

// Generate returns a complete branch graph for durable worker tests.
func (generatedStoryModel) Generate(context.Context, agent.ModelInput) (agent.ModelOutput, error) {
	return agent.ModelOutput{Answer: `{"reply":"故事已生成","story":{"start":{"title":"出发","lines":["站在车站"],"choices":[{"text":"留下","next":"home"},{"text":"远行","next":"away"}]},"home":{"title":"留下","ending":"家乡"},"away":{"title":"远行","ending":"城市"}}}`, Tokens: 1}, nil
}

// TestGeneratedStoryCommitsWithChat checks that a completed conversation creates a persistent story revision.
func TestGeneratedStoryCommitsWithChat(t *testing.T) {
	ctx, repo, svc, projects, owner, initial := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, initial.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.Send(ctx, owner, initial.ID, conversation.ID, "story", d.SendInput{Content: "生成完整故事"})
	if err != nil {
		t.Fatal(err)
	}
	worker := routedTestWorker(repo, generatedStoryModel{}, "screenplay")
	if _, err = worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := svc.Job(ctx, owner, initial.ID, sent.RunID)
	if err != nil || job.Status != d.Succeeded {
		t.Fatalf("job: %+v %v", job, err)
	}
	var result struct {
		AppliedRevisionID string `json:"appliedRevisionId"`
	}
	if json.Unmarshal(job.Result, &result) != nil || result.AppliedRevisionID == "" {
		t.Fatalf("missing applied revision: %s", job.Result)
	}
	current, err := projects.Get(ctx, owner, initial.ID)
	if err != nil || current.RevisionID != result.AppliedRevisionID {
		t.Fatalf("project did not advance: %+v %v", current, err)
	}
	if len(current.Story) == 0 || !json.Valid(current.Story) {
		t.Fatalf("story missing: %s", current.Story)
	}
	before, err := projects.Revision(ctx, owner, initial.ID, initial.RevisionID)
	if err != nil || string(before.Story) != string(initial.Story) {
		t.Fatalf("input revision changed: %s %v", before.Story, err)
	}
}

// TestGeneratedStoryRejectsStaleRevision ensures a queued answer cannot overwrite later edits.
func TestGeneratedStoryRejectsStaleRevision(t *testing.T) {
	ctx, repo, svc, projects, owner, initial := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, initial.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.Send(ctx, owner, initial.ID, conversation.ID, "stale-story", d.SendInput{Content: "生成完整故事"})
	if err != nil {
		t.Fatal(err)
	}
	title := "Manually changed"
	changed, err := projects.Change(ctx, owner, initial.ID, "manual", workspace.ChangeInput{BaseRevisionID: initial.RevisionID, Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	worker := routedTestWorker(repo, generatedStoryModel{}, "screenplay")
	if _, err = worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := svc.Job(ctx, owner, initial.ID, sent.RunID)
	if err != nil || job.Status != d.Failed {
		t.Fatalf("stale job: %+v %v", job, err)
	}
	current, err := projects.Get(ctx, owner, initial.ID)
	if err != nil || current.RevisionID != changed.RevisionID || current.Title != title {
		t.Fatalf("stale answer overwrote project: %+v %v", current, err)
	}
}
