package pipeline

import (
	"encoding/json"
	"testing"

	d "server-greate/internal/domain/runtime"
)

// TestBuildVideoPlansUsesLatestCompleteNodeShots keeps old batches under one parent out of regenerated videos.
func TestBuildVideoPlansUsesLatestCompleteNodeShots(t *testing.T) {
	story := map[string]json.RawMessage{"start": json.RawMessage(`{}`), "end": json.RawMessage(`{}`)}
	jobs := []d.Job{
		videoImageJob("new-b", "start", "s02", "new"),
		videoImageJob("new-a", "start", "s01", "new"),
		videoImageJob("old-b", "start", "s02", "old"),
		videoImageJob("old-a", "start", "s01", "old"),
		videoImageJob("end-b", "end", "s02", "end-batch"),
		videoImageJob("end-a", "end", "s01", "end-batch"),
	}
	plans, err := buildVideoPlans(mediaScope{Scope: "all"}, story, jobs, "revision")
	if err != nil || len(plans) != 2 || plans[1].NodeID != "start" || plans[1].ImageJobIDs[0] != "new-a" || plans[1].ImageJobIDs[1] != "new-b" || plans[1].Frames[0].ImageJobID != "new-a" || plans[1].Frames[0].Subtitle != "字幕s01" || plans[1].Frames[0].DurationSeconds != 3 || plans[1].Frames[1].DurationSeconds != 5 {
		t.Fatalf("wrong video sources: %+v %v", plans, err)
	}
}

// TestBuildVideoPlansRejectsIncompleteProject requires shots for every selected node.
func TestBuildVideoPlansRejectsIncompleteProject(t *testing.T) {
	story := map[string]json.RawMessage{"start": json.RawMessage(`{}`), "end": json.RawMessage(`{}`)}
	jobs := []d.Job{videoImageJob("a", "start", "s01", "batch"), videoImageJob("b", "start", "s02", "batch")}
	if _, err := buildVideoPlans(mediaScope{Scope: "all"}, story, jobs, "revision"); err == nil {
		t.Fatal("incomplete project received video plans")
	}
}

// TestBuildVideoPlansWaitsForNewestBatch prevents rendering a partial replacement over a complete older board.
func TestBuildVideoPlansWaitsForNewestBatch(t *testing.T) {
	story := map[string]json.RawMessage{"start": json.RawMessage(`{}`)}
	pending := videoImageJob("new-b", "start", "s02", "new")
	pending.Status = d.Queued
	jobs := []d.Job{pending, videoImageJob("new-a", "start", "s01", "new"), videoImageJob("old-b", "start", "s02", "old"), videoImageJob("old-a", "start", "s01", "old")}
	if _, err := buildVideoPlans(mediaScope{Scope: "all"}, story, jobs, "revision"); err == nil {
		t.Fatal("partial newest batch was used for video")
	}
}

// TestBuildVideoPlansUsesLatestShotVersion keeps one frame per shot after prompt regeneration.
func TestBuildVideoPlansUsesLatestShotVersion(t *testing.T) {
	story := map[string]json.RawMessage{"start": json.RawMessage(`{}`)}
	jobs := []d.Job{
		videoImageJob("revised-a", "start", "s01", "same"),
		videoImageJob("old-b", "start", "s02", "same"),
		videoImageJob("old-a", "start", "s01", "same"),
	}
	plans, err := buildVideoPlans(mediaScope{Scope: "node", NodeID: "start"}, story, jobs, "revision")
	if err != nil || len(plans) != 1 || len(plans[0].ImageJobIDs) != 2 || plans[0].ImageJobIDs[0] != "revised-a" || plans[0].ImageJobIDs[1] != "old-b" {
		t.Fatalf("wrong regenerated shot versions: %+v %v", plans, err)
	}
}

// videoImageJob makes an image record in newest-first job order for planner tests.
func videoImageJob(id, node, shot, batch string) d.Job {
	duration := 3
	if shot == "s02" {
		duration = 5
	}
	input, _ := json.Marshal(d.GenerationInput{NodeID: node, ShotID: shot, SourceJobID: "same-parent", BatchID: batch, Subtitle: "字幕" + shot, DurationSeconds: duration})
	return d.Job{ID: id, Kind: d.Image, Status: d.Succeeded, InputRevisionID: "revision", Input: input}
}
