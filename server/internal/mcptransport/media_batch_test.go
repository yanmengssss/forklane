package mcptransport

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	d "server-greate/internal/domain/runtime"
)

func TestParseArtDirectionPromptsInfersMetadata(t *testing.T) {
	raw := json.RawMessage(`{
		"characterSheets": [{"id": "char-lin", "name": "林夏"}],
		"locationSheets": [{"id": "loc-alley", "name": "老街巷口"}],
		"imagePrompts": [
			{"assetId": "char-lin", "prompt": "Character turnaround sheet of Lin"},
			{"assetId": "loc-alley", "prompt": "Empty alley plate"}
		],
		"assetPrompts": [
			{"assetId": "prop-key", "kind": "prop", "name": "黄铜钥匙", "prompt": "Brass key close-up"},
			{"assetId": "char-lin", "prompt": "Duplicate should be skipped"}
		]
	}`)
	items, err := parseArtDirectionPrompts(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 unique prompts, got %d: %+v", len(items), items)
	}
	if items[0].Kind != "character" || items[0].Name != "林夏" {
		t.Fatalf("expected inferred character metadata, got %+v", items[0])
	}
	if items[1].Kind != "location" || items[1].Name != "老街巷口" {
		t.Fatalf("expected inferred location metadata, got %+v", items[1])
	}
	if items[2].Kind != "prop" || items[2].Name != "黄铜钥匙" {
		t.Fatalf("expected explicit prop metadata, got %+v", items[2])
	}
}

func TestSummarizeBatchJobsFiltersAndCounts(t *testing.T) {
	makeJob := func(id, status string, in d.GenerationInput) d.Job {
		raw, _ := json.Marshal(in)
		return d.Job{ID: id, Kind: d.Image, Status: status, Input: raw}
	}
	jobs := []d.Job{
		makeJob("j1", d.Succeeded, d.GenerationInput{BatchID: "b1", SourceDeliverableID: "d1", NodeID: "start", ShotID: "s01"}),
		makeJob("j2", d.Running, d.GenerationInput{BatchID: "b1", SourceDeliverableID: "d1", NodeID: "start", ShotID: "s02"}),
		makeJob("j3", d.Failed, d.GenerationInput{BatchID: "b1", SourceDeliverableID: "d1", NodeID: "n2", ShotID: "s01"}),
		makeJob("j4", d.Succeeded, d.GenerationInput{BatchID: "b2", SourceDeliverableID: "d2", NodeID: "start", ShotID: "s01"}),
	}
	allB1 := summarizeBatchJobs(jobs, "b1", "", "")
	if allB1["total"] != 3 || allB1["succeeded"] != 1 || allB1["running"] != 1 || allB1["failed"] != 1 || allB1["done"] != false {
		t.Fatalf("unexpected batch summary: %+v", allB1)
	}
	n2Only := summarizeBatchJobs(jobs, "b1", "", "n2")
	if n2Only["total"] != 1 || n2Only["failed"] != 1 || n2Only["done"] != true {
		t.Fatalf("unexpected node-filtered summary: %+v", n2Only)
	}
}

func TestCreativeInstructionsIncludePilotAndBatchTools(t *testing.T) {
	text, err := (Dependencies{}).creativeInstructions(context.Background(), "storyboarding")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"样板间", "queue_deliverable_images", "carry_forward_deliverable", "get_batch_status"} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected creative instructions to contain %q", want)
		}
	}
}
