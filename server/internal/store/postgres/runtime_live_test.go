package postgres

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"server-greate/internal/adapters/jev"
	"server-greate/internal/adapters/llm"
	"server-greate/internal/agent"
	"server-greate/internal/config"
	d "server-greate/internal/domain/runtime"
	"server-greate/internal/pipeline"
	"server-greate/skills"
)

// TestLiveChatProviders verifies a complete isolated chat job against configured Jev and chat providers when explicitly enabled.
func TestLiveChatProviders(t *testing.T) {
	if os.Getenv("FORKLANE_TEST_LIVE_PROVIDERS") != "1" {
		t.Skip("set FORKLANE_TEST_LIVE_PROVIDERS=1 to call configured providers")
	}
	raw, err := os.ReadFile("../../../config.local.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg config.Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	conversation, err := svc.CreateConversation(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.Send(ctx, owner, project.ID, conversation.ID, "live-chat", d.SendInput{Content: "请用一句话解释互动剧情，不要修改画布。"})
	if err != nil {
		t.Fatal(err)
	}
	model := llm.NewOpenAI(cfg.Chat.URL(), cfg.Chat.Model, cfg.Chat.Key, time.Duration(cfg.Chat.TimeoutSeconds)*time.Second)
	router := jev.New(cfg.Jev.Endpoint, cfg.Jev.Model, cfg.Jev.Key, time.Duration(cfg.Jev.TimeoutSeconds)*time.Second)
	worker := pipeline.NewWithSkills(repo, func(ctx context.Context, job d.Job) agent.Store { return repo.AgentStore(ctx, job) }, model, skills.Catalog{}, router)
	if worked, err := worker.RunOnce(ctx); err != nil || !worked {
		t.Fatalf("worker result: worked=%v err=%v", worked, err)
	}
	job, err := svc.Job(ctx, owner, project.ID, sent.RunID)
	if err != nil || job.Status != d.Succeeded {
		t.Fatalf("live chat status=%s error=%q err=%v", job.Status, job.Error, err)
	}
	messages, err := svc.Messages(ctx, owner, project.ID, conversation.ID)
	if err != nil || len(messages) != 2 || messages[1].Content == "" {
		t.Fatalf("live chat reply missing: messages=%d err=%v", len(messages), err)
	}
	t.Logf("live chat succeeded: role=%s, reply_length=%d", roleFromResult(job.Result), len(messages[1].Content))
}

// roleFromResult reads the selected role from a successful job without printing private response content.
func roleFromResult(raw json.RawMessage) string {
	var result struct {
		Role string `json:"roleSkill"`
	}
	_ = json.Unmarshal(raw, &result)
	return result.Role
}
