package workspace

import (
	"encoding/json"
	"fmt"
	"testing"
)

// chainStory builds a connected story whose final node is an ending.
func chainStory(t *testing.T, count int) json.RawMessage {
	t.Helper()
	nodes := map[string]any{}
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("node_%04d", i)
		if i == 0 {
			id = "start"
		}
		if i == count-1 {
			nodes[id] = map[string]any{"title": "ending", "ending": true}
		} else {
			nodes[id] = map[string]any{"title": "scene", "autoNext": fmt.Sprintf("node_%04d", i+1)}
		}
	}
	raw, err := json.Marshal(nodes)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestLargeStoriesRemainEditableAndValid covers the former boundary, this screenplay, and the new ceiling.
func TestLargeStoriesRemainEditableAndValid(t *testing.T) {
	for _, count := range []int{101, 112, 1000} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			raw, err := NormalizeStory(chainStory(t, count))
			if err != nil {
				t.Fatal(err)
			}
			var nodes map[string]json.RawMessage
			if err = json.Unmarshal(raw, &nodes); err != nil || len(nodes) != count {
				t.Fatalf("node count changed: got %d, want %d, error %v", len(nodes), count, err)
			}
			if report := ValidateStory(raw); !report.Valid || !report.Complete {
				t.Fatalf("connected large story was rejected: %+v", report)
			}
		})
	}
}

// TestOversizedStoriesFailBeforeGraphTraversal checks write and standalone validation enforce the same ceiling.
func TestOversizedStoriesFailBeforeGraphTraversal(t *testing.T) {
	raw := chainStory(t, 1001)
	if _, err := NormalizeStory(raw); err == nil {
		t.Fatal("oversized story was accepted")
	}
	report := ValidateStory(raw)
	if report.Valid || len(report.Issues) != 1 || report.Issues[0].Code != "node_limit" {
		t.Fatalf("unexpected oversized validation: %+v", report)
	}
}
