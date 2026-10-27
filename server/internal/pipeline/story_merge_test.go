package pipeline

import (
	"encoding/json"
	"testing"
)

// TestRetainSceneAssets preserves media fields while accepting new branch content.
func TestRetainSceneAssets(t *testing.T) {
	before := json.RawMessage(`{"start":{"title":"旧开场","poster":"asset-1","shots":["镜头一"],"choices":[{"id":"old","text":"旧选择","next":"end"}]},"end":{"ending":"旧结局"}}`)
	after := json.RawMessage(`{"start":{"title":"新开场","choices":[{"id":"new-1","text":"留下","next":"home"},{"id":"new-2","text":"远行","next":"away"}]},"home":{"ending":"家乡"},"away":{"ending":"城市"}}`)
	merged, err := retainSceneAssets(before, after)
	if err != nil {
		t.Fatal(err)
	}
	var nodes map[string]struct {
		Title, Poster string
		Shots         []string
	}
	if json.Unmarshal(merged, &nodes) != nil || nodes["start"].Poster != "asset-1" || len(nodes["start"].Shots) != 1 || nodes["start"].Title != "新开场" {
		t.Fatalf("media or story lost: %s", merged)
	}
}
