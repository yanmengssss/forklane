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
	chosen map[string]string
	queued d.Job
}

// RevisionStory supplies the immutable node fixture used by media scope validation.
func (r *assetTestRepo) RevisionStory(_ context.Context, job d.Job) (json.RawMessage, error) {
	if job.ProjectID != "project" || job.InputRevisionID != "revision" {
		return nil, d.ErrNotFound
	}
	return json.RawMessage(`{"start":{"ending":true}}`), nil
}

// AssetSelections returns selected image versions for the fixture assets.
func (r *assetTestRepo) AssetSelections(context.Context, string, string, string) (map[string]string, error) {
	return r.chosen, nil
}

// AssetLinks returns every catalog association in the fixture revision.
func (r *assetTestRepo) AssetLinks(context.Context, string, string, string) ([]d.AssetImageLink, error) {
	items := make([]d.AssetImageLink, 0, len(r.links))
	for _, link := range r.links {
		items = append(items, link)
	}
	return items, nil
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
	job, err := service.GenerateShotVersion(context.Background(), "owner", "project", image.ID, "key", "new frame", nil)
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

// TestGenerateShotVersionResolvesEverySelectedAsset verifies stable asset IDs become image references without a three-item cap.
func TestGenerateShotVersionResolvesEverySelectedAsset(t *testing.T) {
	parent := assetFixtureJob("board-parent", d.Chat, d.GenerationInput{}, `{"roleSkill":"storyboarding"}`)
	image := assetFixtureJob("shot-image", d.Image, d.GenerationInput{SourceJobID: parent.ID, BatchID: "batch", AssetID: "start/s01", NodeID: "start", ShotID: "s01", Prompt: "old"}, `{}`)
	repo := &assetTestRepo{jobs: map[string]d.Job{parent.ID: parent, image.ID: image}, links: map[string]d.AssetImageLink{}, chosen: map[string]string{}}
	ids := []string{"hero", "harbor", "lamp", "phone"}
	for _, id := range ids {
		ref := assetFixtureJob(id+"-image", d.Image, d.GenerationInput{AssetID: id, AssetKind: "prop", AssetName: id, Prompt: id}, `{}`)
		repo.jobs[ref.ID] = ref
		repo.links[ref.ID] = d.AssetImageLink{ImageJobID: ref.ID, AssetID: id, Kind: "prop", Name: id, Prompt: id}
		repo.chosen[id] = ref.ID
	}
	service := New(repo, func(context.Context, string, string) (string, error) { return "revision", nil })
	job, err := service.GenerateShotVersion(context.Background(), "owner", "project", image.ID, "key", "new frame", &ids)
	if err != nil {
		t.Fatal(err)
	}
	var input d.GenerationInput
	if err := json.Unmarshal(job.Input, &input); err != nil {
		t.Fatal(err)
	}
	if len(input.ReferenceAssetIDs) != 4 || len(input.ReferenceImageJobIDs) != 4 || input.ReferenceAssetIDs[0] != "hero" || input.ReferenceImageJobIDs[0] != "hero-image" {
		t.Fatalf("wrong shot references: %+v", input)
	}
	invalid := []string{"unknown"}
	if _, err := service.GenerateShotVersion(context.Background(), "owner", "project", image.ID, "key-2", "new frame", &invalid); err == nil {
		t.Fatal("unknown asset was accepted")
	}
	delete(repo.chosen, "phone")
	pending := []string{"phone"}
	pendingJob, err := service.GenerateShotVersion(context.Background(), "owner", "project", image.ID, "key-3", "new frame", &pending)
	if err != nil {
		t.Fatal(err)
	}
	input = d.GenerationInput{}
	if err := json.Unmarshal(pendingJob.Input, &input); err != nil {
		t.Fatal(err)
	}
	if len(input.ReferenceAssetIDs) != 1 || input.ReferenceAssetIDs[0] != "phone" || len(input.ReferenceImageJobIDs) != 0 {
		t.Fatalf("pending asset association was lost: %+v", input)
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

// TestImportedArtAndShotRegenerationIgnoreHistoricalExecutionSources keeps imported content editable after bundle restore.
func TestImportedArtAndShotRegenerationIgnoreHistoricalExecutionSources(t *testing.T) {
	asset := assetFixtureJob("imported-art", d.Image, d.GenerationInput{AssetID: "hero", AssetKind: "character", AssetName: "Hero", SourceDeliverableID: "imported-outdated-document"}, `{"origin":"imported"}`)
	shot := assetFixtureJob("imported-shot", d.Image, d.GenerationInput{SourceJobID: "unavailable-original-chat", SourceDeliverableID: "imported-outdated-document", AssetID: "start/01", NodeID: "start", ShotID: "01", BatchID: "bundle-batch", Subtitle: "caption", DurationSeconds: 3}, `{"origin":"imported"}`)
	repo := &assetTestRepo{jobs: map[string]d.Job{asset.ID: asset, shot.ID: shot}, links: map[string]d.AssetImageLink{asset.ID: {ImageJobID: asset.ID, AssetID: "hero", Kind: "character", Name: "Hero"}}}
	service := New(repo, func(context.Context, string, string) (string, error) { return "revision", nil })
	art, err := service.GenerateAssetVersion(context.Background(), "owner", "project", "hero", asset.ID, "art-edit", "portrait")
	if err != nil {
		t.Fatal(err)
	}
	var artInput d.GenerationInput
	_ = json.Unmarshal(art.Input, &artInput)
	if artInput.SourceMediaID != asset.ID || artInput.SourceDeliverableID != "" || artInput.SourceJobID != "" || artInput.AssetID != "hero" {
		t.Fatalf("imported art provenance: %+v", artInput)
	}
	frame, err := service.GenerateShotVersion(context.Background(), "owner", "project", shot.ID, "shot-edit", "picture", nil)
	if err != nil {
		t.Fatal(err)
	}
	var frameInput d.GenerationInput
	_ = json.Unmarshal(frame.Input, &frameInput)
	if frameInput.SourceMediaID != shot.ID || frameInput.SourceDeliverableID != "" || frameInput.SourceJobID != "" || frameInput.NodeID != "start" || frameInput.ShotID != "01" || frameInput.BatchID != "bundle-batch" || frameInput.DurationSeconds != 3 {
		t.Fatalf("imported shot provenance: %+v", frameInput)
	}
}

// TestGenerateShotVersionPreserveCompositionPrependsBaseFrame keeps the current shot as Image 1 ahead of selected assets.
func TestGenerateShotVersionPreserveCompositionPrependsBaseFrame(t *testing.T) {
	asset := assetFixtureJob("char-img", d.Image, d.GenerationInput{AssetID: "hero", AssetKind: "character", AssetName: "Hero"}, `{}`)
	shot := assetFixtureJob("shot-1", d.Image, d.GenerationInput{AssetID: "start/01", NodeID: "start", ShotID: "01", BatchID: "batch-1", Subtitle: "caption", DurationSeconds: 4, ReferenceAssetIDs: []string{"hero"}, ReferenceImageJobIDs: []string{asset.ID}}, `{}`)
	repo := &assetTestRepo{
		jobs:   map[string]d.Job{asset.ID: asset, shot.ID: shot},
		links:  map[string]d.AssetImageLink{asset.ID: {ImageJobID: asset.ID, AssetID: "hero", Kind: "character", Name: "Hero"}},
		chosen: map[string]string{"hero": asset.ID},
	}
	service := New(repo, func(context.Context, string, string) (string, error) { return "revision", nil })
	selected := []string{"hero"}
	frame, err := service.GenerateShotVersion(context.Background(), "owner", "project", shot.ID, "refine-1", "fix jacket color", &selected, true)
	if err != nil {
		t.Fatal(err)
	}
	var input d.GenerationInput
	if err := json.Unmarshal(frame.Input, &input); err != nil {
		t.Fatal(err)
	}
	if !input.PreserveComposition || input.SourceMediaID != shot.ID || len(input.ReferenceImageJobIDs) != 2 || input.ReferenceImageJobIDs[0] != shot.ID || input.ReferenceImageJobIDs[1] != asset.ID {
		t.Fatalf("expected base shot prepended before asset ref, got: %+v", input)
	}
}
