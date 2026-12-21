package postgres

import (
	"encoding/json"
	"testing"

	d "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/service/workspace"
)

// TestNodePatchKeepsUnchangedContentAndReplaysAcrossNewHeads checks partial authoring through real revision persistence.
func TestNodePatchKeepsUnchangedContentAndReplaysAcrossNewHeads(t *testing.T) {
	ctx, _, _, projects, owner, p := runtimeFixture(t)
	base, err := projects.Change(ctx, owner, p.ID, "graph", workspace.ChangeInput{BaseRevisionID: p.RevisionID, Story: json.RawMessage(`{"start":{"title":"before","choices":[{"id":"choice","next":"end","text":"go"}]},"end":{"ending":true,"custom":"keep"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	input := workspace.PatchInput{BaseRevisionID: base.RevisionID, UpsertNodes: map[string]json.RawMessage{"start": json.RawMessage(`{"title":"after","choices":[{"id":"choice","next":"end","text":"go"}]}`)}}
	changed, err := projects.Patch(ctx, owner, p.ID, "patch", input)
	if err != nil {
		t.Fatal(err)
	}
	var nodes map[string]json.RawMessage
	_ = json.Unmarshal(changed.Story, &nodes)
	var ending struct {
		Custom string `json:"custom"`
	}
	_ = json.Unmarshal(nodes["end"], &ending)
	if ending.Custom != "keep" {
		t.Fatal("patch lost unrelated content")
	}
	replay, err := projects.Patch(ctx, owner, p.ID, "patch", input)
	if err != nil || replay.RevisionID != changed.RevisionID {
		t.Fatalf("patch replay failed: %v", err)
	}
	if _, err = projects.Patch(ctx, owner, p.ID, "stale", input); err == nil {
		t.Fatal("stale patch overwrote current head")
	}
	if _, err = projects.Patch(ctx, "foreign", p.ID, "foreign", input); err == nil {
		t.Fatal("foreign patch accepted")
	}
}

// TestMediaScopeAndImportBatchIdempotency checks scope validation and explicit imported storyboard batch identity.
func TestMediaScopeAndImportBatchIdempotency(t *testing.T) {
	ctx, _, runs, _, owner, p := runtimeFixture(t)
	if _, err := runs.Generate(ctx, owner, p.ID, "unknown-node", d.GenerationInput{Mode: d.Image, InputRevisionID: p.RevisionID, NodeID: "absent", Prompt: "picture"}); err == nil {
		t.Fatal("image accepted a nonexistent node without a creative source")
	}
	in := d.GenerationInput{Mode: d.Image, InputRevisionID: p.RevisionID, NodeID: "start", ShotID: "shot", DurationSeconds: 4, BatchID: "import-user-a"}
	if _, err := runs.RegisterMedia(ctx, owner, p.ID, "upload", "dddddddddddddddddddddddddddddddd", in, json.RawMessage(`{"sha256":"same"}`)); err != nil {
		t.Fatal(err)
	}
	in.BatchID = "import-user-b"
	if _, err := runs.RegisterMedia(ctx, owner, p.ID, "upload", "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee", in, json.RawMessage(`{"sha256":"same"}`)); err == nil {
		t.Fatal("changed user batch was treated as an idempotent retry")
	}
}

// TestDisabledLegacyChatRejectsRetry keeps failed legacy tasks from reentering a media-only worker queue.
func TestDisabledLegacyChatRejectsRetry(t *testing.T) {
	ctx, _, runs, _, owner, p := runtimeFixture(t)
	conversation, err := runs.CreateConversation(ctx, owner, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := runs.Send(ctx, owner, p.ID, conversation.ID, "chat", d.SendInput{Content: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = runs.Cancel(ctx, owner, p.ID, sent.RunID); err != nil {
		t.Fatal(err)
	}
	runs.SetLegacyChatEnabled(false)
	if _, err = runs.Retry(ctx, owner, p.ID, sent.RunID); err == nil {
		t.Fatal("disabled chat was requeued")
	}
}
