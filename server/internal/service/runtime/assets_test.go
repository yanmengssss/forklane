package runtime

import (
	"context"
	"encoding/json"
	"testing"

	d "server-greate/internal/domain/runtime"
)

type assetTestRepo struct {
	Repository
	jobs   map[string]d.Job
	links  map[string]d.AssetImageLink
	queued d.Job
}

// AssetLink returns a saved asset identity for the fixture image.
func (r *assetTestRepo) AssetLink(_ context.Context, _, _, _, imageID string) (d.AssetImageLink, error) {
	link, ok := r.links[imageID]
	if !ok {
		return d.AssetImageLink{}, d.ErrNotFound
	}
	return link, nil
}

// SetAssetLink captures a checked asset image in the fixture catalog.
func (r *assetTestRepo) SetAssetLink(_ context.Context, _, _, _ string, link d.AssetImageLink) error {
	if r.links == nil {
		r.links = map[string]d.AssetImageLink{}
	}
	r.links[link.ImageJobID] = link
	return nil
}

// RemoveAssetLink removes a checked image from the fixture catalog.
func (r *assetTestRepo) RemoveAssetLink(_ context.Context, _, _, _, imageID string) error {
	delete(r.links, imageID)
	return nil
}

// Job returns an owned fixture job for asset version tests.
func (r *assetTestRepo) Job(_ context.Context, _, _, id string) (d.Job, error) {
	job, ok := r.jobs[id]
	if !ok {
		return d.Job{}, d.ErrNotFound
	}
	return job, nil
}

// Replay starts a fresh request in these asset version tests.
func (r *assetTestRepo) Replay(context.Context, string, string, string, string, string, json.RawMessage) (d.Job, bool, error) {
	return d.Job{}, false, nil
}

// Enqueue captures the generated image task without a database.
func (r *assetTestRepo) Enqueue(_ context.Context, job d.Job, _ string, _ *d.Message) (d.Job, error) {
	r.queued = job
	return job, nil
}

// TestGenerateAssetVersionCopiesArtIdentityAndReference verifies the edited image stays under its art asset.
func TestGenerateAssetVersionCopiesArtIdentityAndReference(t *testing.T) {
	parent := assetFixtureJob("art-parent", d.Chat, d.GenerationInput{}, `{"roleSkill":"art-direction"}`)
	image := assetFixtureJob("art-image", d.Image, d.GenerationInput{SourceJobID: parent.ID, AssetID: "hero", Prompt: "old"}, `{}`)
	repo := &assetTestRepo{jobs: map[string]d.Job{parent.ID: parent, image.ID: image}, links: map[string]d.AssetImageLink{image.ID: {ImageJobID: image.ID, AssetID: "hero", Kind: "character", Name: "主人公", Prompt: "old"}}}
	service := New(repo, func(context.Context, string, string) (string, error) { return "revision", nil })
	job, err := service.GenerateAssetVersion(context.Background(), "owner", "project", "hero", image.ID, "key", "new portrait")
	if err != nil {
		t.Fatal(err)
	}
	var input d.GenerationInput
	if err := json.Unmarshal(job.Input, &input); err != nil {
		t.Fatal(err)
	}
	if input.AssetID != "hero" || input.Prompt != "new portrait" || input.SourceJobID != parent.ID || len(input.ReferenceImageJobIDs) != 1 || input.ReferenceImageJobIDs[0] != image.ID {
		t.Fatalf("wrong art version input: %+v", input)
	}
	if _, err := service.GenerateAssetVersion(context.Background(), "owner", "project", "other", image.ID, "key-2", "new portrait"); err == nil {
		t.Fatal("cross-asset image was accepted")
	}
}

// TestGenerateShotVersionKeepsBatchAndTiming verifies a revised frame remains in its storyboard batch.
func TestGenerateShotVersionKeepsBatchAndTiming(t *testing.T) {
	parent := assetFixtureJob("board-parent", d.Chat, d.GenerationInput{}, `{"roleSkill":"storyboarding"}`)
	image := assetFixtureJob("shot-image", d.Image, d.GenerationInput{SourceJobID: parent.ID, BatchID: "batch", AssetID: "start/s01", NodeID: "start", ShotID: "s01", Subtitle: "字幕", DurationSeconds: 3, Prompt: "old"}, `{}`)
	repo := &assetTestRepo{jobs: map[string]d.Job{parent.ID: parent, image.ID: image}}
	service := New(repo, func(context.Context, string, string) (string, error) { return "revision", nil })
	job, err := service.GenerateShotVersion(context.Background(), "owner", "project", image.ID, "key", "new frame")
	if err != nil {
		t.Fatal(err)
	}
	var input d.GenerationInput
	if err := json.Unmarshal(job.Input, &input); err != nil {
		t.Fatal(err)
	}
	if input.BatchID != "batch" || input.NodeID != "start" || input.ShotID != "s01" || input.Subtitle != "字幕" || input.DurationSeconds != 3 || input.Prompt != "new frame" {
		t.Fatalf("wrong shot version input: %+v", input)
	}
}

// TestMarkAssetImageAssociatesExistingShotPrompt verifies checkbox changes catalog metadata without changing the shot.
func TestMarkAssetImageAssociatesExistingShotPrompt(t *testing.T) {
	image := assetFixtureJob("shot-image", d.Image, d.GenerationInput{AssetID: "start/s01", NodeID: "start", ShotID: "s01", Prompt: "暴雨港口"}, `{}`)
	repo := &assetTestRepo{jobs: map[string]d.Job{image.ID: image}}
	service := New(repo, func(context.Context, string, string) (string, error) { return "revision", nil })
	link, err := service.MarkAssetImage(context.Background(), "owner", "project", image.ID, "location", "港口")
	if err != nil || link.AssetID != "manual/shot-image" || link.Prompt != "暴雨港口" {
		t.Fatalf("asset link missing: %+v %v", link, err)
	}
	if err := service.UnmarkAssetImage(context.Background(), "owner", "project", image.ID); err != nil || len(repo.links) != 0 {
		t.Fatalf("asset link was not removed: %+v %v", repo.links, err)
	}
}

// assetFixtureJob creates a completed owned job with serialized input and result.
func assetFixtureJob(id, kind string, input d.GenerationInput, result string) d.Job {
	raw, _ := json.Marshal(input)
	return d.Job{ID: id, Kind: kind, Status: d.Succeeded, InputRevisionID: "revision", Input: raw, Result: json.RawMessage(result)}
}
