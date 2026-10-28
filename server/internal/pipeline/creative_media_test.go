package pipeline

import (
	"context"
	"encoding/json"
	"testing"

	"server-greate/internal/agent"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
)

type selectedAssetQueue struct {
	Queue
	selections map[string]string
}

type catalogAssetQueue struct {
	selectedAssetQueue
	links []d.AssetImageLink
}

// AssetLinks returns catalog metadata including assets without completed images.
func (q catalogAssetQueue) AssetLinks(context.Context, string, string, string) ([]d.AssetImageLink, error) {
	return q.links, nil
}

// AssetSelections returns the selected image for each stable asset ID.
func (q selectedAssetQueue) AssetSelections(context.Context, string, string, string) (map[string]string, error) {
	return q.selections, nil
}

// TestRoleMediaToolsSubmitOnlyTheirQueueKind verifies the separate role capabilities.
func TestRoleMediaToolsSubmitOnlyTheirQueueKind(t *testing.T) {
	cases := []struct {
		role     string
		artifact string
		kind     string
	}{
		{"art-direction", `{"imagePrompts":[{"assetId":"character-a","prompt":"角色肖像"}]}`, d.Image},
		{"asset-generation", `{"assetPrompts":[{"assetId":"character-a","kind":"character","name":"主角","prompt":"角色肖像"}]}`, d.Image},
		{"storyboarding", `{"nodeBoards":{"start":{"shots":[{"shotId":"s1","imagePrompt":"街角远景"}]}}}`, d.Image},
		{"video-production", `{"videoPlans":[{"assetId":"start-video","nodeId":"start","imageJobIds":["image-1"],"secondsPerImage":3}]}`, d.Video},
	}
	for _, item := range cases {
		t.Run(item.role, func(t *testing.T) {
			store := &skillStore{tasks: map[string]domain.Task{}}
			submitter := &testMediaSubmitter{}
			worker := New(nil, func(context.Context, d.Job) agent.Store { return store }, nil)
			worker.SetMediaSubmitter(submitter)
			parent := d.Job{ID: "chat-1", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat}
			jobs, err := worker.submitRoleMedia(context.Background(), parent, item.role, json.RawMessage(item.artifact))
			if err != nil || len(jobs) != 1 || len(submitter.inputs) != 1 || submitter.inputs[0].Mode != item.kind || submitter.inputs[0].SourceJobID != parent.ID || submitter.inputs[0].BatchID == "" {
				t.Fatalf("role submission failed: jobs=%+v inputs=%+v err=%v", jobs, submitter.inputs, err)
			}
			if jobs[0].Status != d.Queued {
				t.Fatalf("Agent waited for media completion: %+v", jobs[0])
			}
			if item.role == "asset-generation" && (submitter.inputs[0].AssetKind != "character" || submitter.inputs[0].AssetName != "主角") {
				t.Fatalf("asset metadata missing before enqueue: %+v", submitter.inputs[0])
			}
		})
	}
}

// TestSubmissionKeySeparatesRevisedBatches preserves replay only for identical deliverables.
func TestSubmissionKeySeparatesRevisedBatches(t *testing.T) {
	first := submissionKey("parent", "storyboarding", "node/shot", "batch-a")
	if first != submissionKey("parent", "storyboarding", "node/shot", "batch-a") || first == submissionKey("parent", "storyboarding", "node/shot", "batch-b") {
		t.Fatal("submission key did not distinguish storyboard batches")
	}
}

// TestStoryboardReferencesRequireAssetIDs rejects image task IDs in storyboard output.
func TestStoryboardReferencesRequireAssetIDs(t *testing.T) {
	parent := d.Job{ID: "chat-1", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat}
	for _, item := range []struct {
		reference string
		accepted  bool
	}{
		{"character-main", true},
		{"image-job-1", false},
	} {
		submitter := &testMediaSubmitter{}
		store := &skillStore{tasks: map[string]domain.Task{}}
		worker := New(selectedAssetQueue{selections: map[string]string{"character-main": "image-job-1"}}, func(context.Context, d.Job) agent.Store { return store }, nil)
		worker.SetMediaSubmitter(submitter)
		artifact := map[string]any{"nodeBoards": map[string]any{"start": map[string]any{"shots": []map[string]any{{"shotId": "s1", "imagePrompt": "街角远景", "referenceAssetIds": []string{item.reference}}}}}}
		raw, _ := json.Marshal(artifact)
		_, err := worker.submitRoleMedia(context.Background(), parent, "storyboarding", raw)
		if (err == nil) != item.accepted {
			t.Fatalf("reference %q accepted=%v, err=%v", item.reference, item.accepted, err)
		}
		if item.accepted && (len(submitter.inputs) != 1 || len(submitter.inputs[0].ReferenceImageJobIDs) != 1 || submitter.inputs[0].ReferenceImageJobIDs[0] != "image-job-1") {
			t.Fatalf("selected asset was not resolved to its image: %+v", submitter.inputs)
		}
		if !item.accepted && len(submitter.inputs) != 0 {
			t.Fatalf("invalid reference submitted an image: %+v", submitter.inputs)
		}
	}
}

// TestStoryboardKeepsPendingAssetIDs verifies semantic associations survive before reference images finish.
func TestStoryboardKeepsPendingAssetIDs(t *testing.T) {
	parent := d.Job{ID: "chat-1", Epoch: 1, Owner: "owner", ProjectID: "project", InputRevisionID: "rev", Kind: d.Chat}
	submitter := &testMediaSubmitter{}
	store := &skillStore{tasks: map[string]domain.Task{}}
	queue := catalogAssetQueue{selectedAssetQueue: selectedAssetQueue{selections: map[string]string{}}, links: []d.AssetImageLink{{AssetID: "hero", ImageJobID: "pending-image", Kind: "character", Name: "主角"}}}
	worker := New(queue, func(context.Context, d.Job) agent.Store { return store }, nil)
	worker.SetMediaSubmitter(submitter)
	artifact := json.RawMessage(`{"nodeBoards":{"start":{"shots":[{"shotId":"s1","imagePrompt":"人物近景","referenceAssetIds":["hero"]}]}}}`)
	_, err := worker.submitRoleMedia(context.Background(), parent, "storyboarding", artifact)
	if err != nil || len(submitter.inputs) != 1 || len(submitter.inputs[0].ReferenceAssetIDs) != 1 || submitter.inputs[0].ReferenceAssetIDs[0] != "hero" || len(submitter.inputs[0].ReferenceImageJobIDs) != 0 {
		t.Fatalf("pending asset was not kept as a stable ID: %+v %v", submitter.inputs, err)
	}
}
