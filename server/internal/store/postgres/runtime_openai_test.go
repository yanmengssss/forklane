package postgres

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"server-greate/internal/adapters/llm"
	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/service/workspace"
	"strings"
	"testing"
	"time"
)

// TestOpenAIWorkerConversation verifies real HTTP adapter wiring, previous turns and immutable scene context.
func TestOpenAIWorkerConversation(t *testing.T) {
	ctx, repo, svc, _, owner, p := runtimeFixture(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Messages []agent.ChatMessage `json:"messages"`
			Stream   bool                `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		raw, _ := json.Marshal(body.Messages)
		if !strings.Contains(string(raw), p.RevisionID) || !strings.Contains(string(raw), "start") {
			t.Error("missing immutable project context")
		}
		if calls == 2 && (!strings.Contains(string(raw), "角色叫阿岔") || !strings.Contains(string(raw), "已经记住")) {
			t.Error("missing preceding conversation")
		}
		if !body.Stream {
			t.Error("plain chat did not request model streaming")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"已经\"}}]}\n\n"))
		w.(http.Flusher).Flush()
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"记住\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer upstream.Close()
	worker := routedTestWorker(repo, llm.NewOpenAI(upstream.URL, "test-model", "test-key", time.Second), "creative-partner")
	c, err := svc.CreateConversation(ctx, owner, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"角色叫阿岔", "他叫什么？"} {
		sent, err := svc.Send(ctx, owner, p.ID, c.ID, "", d.SendInput{Content: content, Context: json.RawMessage(`{"nodeId":"start"}`)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = worker.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		job, err := svc.Job(ctx, owner, p.ID, sent.RunID)
		var result struct {
			Provider string `json:"provider"`
		}
		decodeErr := json.Unmarshal(job.Result, &result)
		if err != nil || decodeErr != nil || job.Status != d.Succeeded || result.Provider != "openai" {
			t.Fatalf("job failed: %+v %v", job, err)
		}
		progress, progressErr := svc.Progress(ctx, owner, p.ID, sent.RunID)
		if progressErr != nil || !progress.StartedAt.Equal(job.CreatedAt) || progress.EndedAt == nil || progress.EndedAt.Before(progress.StartedAt) || len(progress.Items) == 0 {
			t.Fatalf("progress timing: %+v %v", progress, progressErr)
		}
	}
	messages, err := svc.Messages(ctx, owner, p.ID, c.ID)
	if err != nil || len(messages) != 4 || messages[3].Content != "已经记住" || calls != 2 {
		t.Fatalf("conversation result: %+v %v calls=%d", messages, err, calls)
	}
}

// TestOpenAIWorkerDraftPersists checks that the process stream exposes text before the model finishes.
func TestOpenAIWorkerDraftPersists(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	first := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"开始\"}}]}\n\n"))
		w.(http.Flusher).Flush()
		close(first)
		<-release
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"完成\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer upstream.Close()
	worker := routedTestWorker(repo, llm.NewOpenAI(upstream.URL, "test-model", "test-key", 5*time.Second), "creative-partner")
	conversation, err := svc.CreateConversation(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.Send(ctx, owner, project.ID, conversation.ID, "", d.SendInput{Content: "简要回答", Context: json.RawMessage(`{"nodeId":"start"}`)})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, runErr := worker.RunOnce(ctx); done <- runErr }()
	select {
	case <-first:
	case <-time.After(3 * time.Second):
		t.Fatal("model did not start streaming")
	}
	var progress d.ProgressSnapshot
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		progress, err = svc.Progress(ctx, owner, project.ID, sent.RunID)
		if err != nil {
			t.Fatal(err)
		}
		if progress.Draft == "开始" {
			break
		}
	}
	if progress.Draft != "开始" {
		t.Fatalf("no live draft: %+v", progress)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// TestRevisionStyleUsesOwnedSnapshot checks that skill selection follows the immutable authorized revision.
func TestRevisionStyleUsesOwnedSnapshot(t *testing.T) {
	ctx, repo, _, projects, owner, _ := runtimeFixture(t)
	p, err := projects.Create(ctx, owner, "", workspace.CreateInput{Title: "Life simulation", Style: "life_sim", Story: json.RawMessage(`{"start":{"ending":true}}`)})
	if err != nil {
		t.Fatal(err)
	}
	job := d.Job{Owner: owner, ProjectID: p.ID, InputRevisionID: p.RevisionID}
	style, err := repo.RevisionStyle(ctx, job)
	if err != nil || style != "life_sim" {
		t.Fatalf("revision style: %q %v", style, err)
	}
	job.Owner = "intruder"
	if _, err := repo.RevisionStyle(ctx, job); err == nil {
		t.Fatal("cross-owner revision style lookup accepted")
	}
}
