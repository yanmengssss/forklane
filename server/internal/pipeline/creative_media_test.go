package pipeline

import (
	"context"
	"encoding/json"
	"testing"

	"server-greate/internal/agent"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
)

// TestRoleMediaToolsSubmitOnlyTheirQueueKind verifies the separate role capabilities.
func TestRoleMediaToolsSubmitOnlyTheirQueueKind(t *testing.T) {
	cases := []struct {
		role     string
		artifact string
		kind     string
	}{
		{"art-direction", `{"imagePrompts":[{"assetId":"character-a","prompt":"角色肖像"}]}`, d.Image},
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
