package workspace

import (
	"encoding/json"
	"fmt"
	"testing"

	d "server-greate/internal/domain/workspace"
)

// TestLargeNodePatchesUseTheStoryCapacity checks full-size edits and the one-over-boundary rejection.
func TestLargeNodePatchesUseTheStoryCapacity(t *testing.T) {
	for _, count := range []int{112, 1000, 1001} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			upserts := map[string]json.RawMessage{}
			for i := 0; i < count; i++ {
				id := fmt.Sprintf("node_%04d", i)
				if i == 0 {
					id = "start"
				}
				if i == count-1 {
					upserts[id] = json.RawMessage(`{"ending":true}`)
				} else {
					upserts[id] = json.RawMessage(fmt.Sprintf(`{"autoNext":"node_%04d"}`, i+1))
				}
			}
			raw, err := patchStory(json.RawMessage(`{}`), upserts, nil)
			if count == 1001 {
				if err == nil {
					t.Fatal("oversized patch was accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = d.NormalizeStory(raw); err != nil {
				t.Fatalf("patch result could not be saved: %v", err)
			}
			if report := d.ValidateStory(raw); !report.Valid || !report.Complete {
				t.Fatalf("patch lost graph continuity: %+v", report)
			}
		})
	}
}

// TestPatchCannotGrowAnExistingStoryPastCapacity checks the ordinary domain write still guards the merged total.
func TestPatchCannotGrowAnExistingStoryPastCapacity(t *testing.T) {
	nodes := map[string]json.RawMessage{"start": json.RawMessage(`{"ending":true}`)}
	for i := 1; i < 1000; i++ {
		nodes[fmt.Sprint(i)] = json.RawMessage(`{"ending":true}`)
	}
	base, err := json.Marshal(nodes)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := patchStory(base, map[string]json.RawMessage{"extra": json.RawMessage(`{"ending":true}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.NormalizeStory(merged); err == nil {
		t.Fatal("small patch grew the saved story beyond capacity")
	}
}
