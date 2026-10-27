package runtime

import (
	"context"
	"encoding/json"
	"testing"
)

// TestResolveContextAcceptsAssetTask verifies the asset shortcut reaches the Agent with its task intact.
func TestResolveContextAcceptsAssetTask(t *testing.T) {
	service := &Service{}
	resolved, err := service.resolveContext(context.Background(), "project", "revision", json.RawMessage(`{"scope":"all","task":"assets"}`))
	if err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]string
	if err := json.Unmarshal(resolved, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot["task"] != "assets" || snapshot["scope"] != "all" || snapshot["inputRevisionId"] != "revision" {
		t.Fatalf("asset task context was changed: %+v", snapshot)
	}
	if _, err := service.resolveContext(context.Background(), "project", "revision", json.RawMessage(`{"scope":"all","task":"unknown"}`)); err == nil {
		t.Fatal("unsupported task was accepted")
	}
}
