package postgres

import (
	"encoding/json"
	"testing"

	d "server-greate/internal/domain/runtime"
	creative "server-greate/internal/service/creative"
	workspace "server-greate/internal/service/workspace"
)

// TestCreativeDocumentsEnforceOwnerRevisionAndReplay exercises independent durable creative records.
func TestCreativeDocumentsEnforceOwnerRevisionAndReplay(t *testing.T) {
	ctx, repo, runs, projects, owner, project := runtimeFixture(t)
	service := creative.New(NewCreative(repo.pool), projects)
	input := creative.SaveInput{BaseRevisionID: project.RevisionID, Kind: "storyboarding", Content: json.RawMessage(`{"nodeBoards":{"start":{"shots":[{"shotId":"01"}]}}}`)}
	document, err := service.Save(ctx, owner, project.ID, "board-1", input)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := service.Save(ctx, owner, project.ID, "board-1", input)
	if err != nil || replayed.ID != document.ID {
		t.Fatalf("retry changed document: %+v %v", replayed, err)
	}
	if _, err = service.Get(ctx, "another-owner", project.ID, document.ID); err == nil {
		t.Fatal("foreign owner read document")
	}
	if _, err = service.Save(ctx, "another-owner", project.ID, "foreign", input); err == nil {
		t.Fatal("foreign owner wrote document")
	}
	changed := input
	changed.Content = json.RawMessage(`{"nodeBoards":{}}`)
	if _, err = service.Save(ctx, owner, project.ID, "board-1", changed); err == nil {
		t.Fatal("key reused for changed content")
	}
	image := d.GenerationInput{Mode: d.Image, InputRevisionID: project.RevisionID, SourceDeliverableID: document.ID, NodeID: "start", ShotID: "01", BatchID: "board-batch", Prompt: "a person", DurationSeconds: 4}
	job, err := runs.Generate(ctx, owner, project.ID, "image-1", image)
	if err != nil {
		t.Fatalf("independent storyboard image rejected: %v", err)
	}
	if job.ConversationID != "" {
		t.Fatal("external image acquired a fake conversation")
	}
	image.ShotID = "missing"
	if _, err = runs.Generate(ctx, owner, project.ID, "bad-shot", image); err == nil {
		t.Fatal("undeclared shot accepted")
	}
	updated, err := projects.Change(ctx, owner, project.ID, "edit", workspace.ChangeInput{BaseRevisionID: project.RevisionID, Story: json.RawMessage(`{"start":{"ending":true,"title":"changed"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.Save(ctx, owner, project.ID, "old-version", input); err == nil {
		t.Fatal("stale document accepted")
	}
	replayed, err = service.Save(ctx, owner, project.ID, "board-1", input)
	if err != nil || replayed.ID != document.ID {
		t.Fatalf("retry after head update failed: %v", err)
	}
	items, err := service.List(ctx, owner, project.ID)
	if err != nil || len(items) != 1 || !items[0].Outdated {
		t.Fatalf("outdated documents missing: %+v %v", items, err)
	}
	image.InputRevisionID = updated.RevisionID
	image.ShotID = "01"
	if _, err = runs.Generate(ctx, owner, project.ID, "stale-source", image); err == nil {
		t.Fatal("stale source document accepted")
	}
}

// TestImportedMediaInheritanceAndRestore preserves old assets without crossing a restored branch.
func TestImportedMediaInheritanceAndRestore(t *testing.T) {
	ctx, repo, runs, projects, owner, project := runtimeFixture(t)
	input := d.GenerationInput{Mode: d.Image, InputRevisionID: project.RevisionID, NodeID: "start", ShotID: "01", BatchID: "import-batch", DurationSeconds: 4}
	first, err := runs.RegisterMedia(ctx, owner, project.ID, "import-first", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", input, json.RawMessage(`{"mediaType":"image/png","sha256":"one"}`))
	if err != nil {
		t.Fatal(err)
	}
	var metadata map[string]any
	_ = json.Unmarshal(first.Result, &metadata)
	if metadata["origin"] != "imported" {
		t.Fatal("import presented as generation")
	}
	updated, err := projects.Change(ctx, owner, project.ID, "edit", workspace.ChangeInput{BaseRevisionID: project.RevisionID, Story: json.RawMessage(`{"start":{"ending":true,"title":"changed"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	media, err := runs.ProjectMedia(ctx, owner, project.ID)
	if err != nil || len(media) != 1 || !media[0].Outdated || media[0].EffectiveRevisionID != updated.RevisionID || media[0].InputRevisionID != project.RevisionID {
		t.Fatalf("media inheritance: %+v %v", media, err)
	}
	if _, err = runs.GenerateShotVersion(ctx, owner, project.ID, first.ID, "redo-shot", "new picture", nil); err != nil {
		t.Fatalf("imported old shot could not regenerate: %v", err)
	}
	input.InputRevisionID = updated.RevisionID
	second, err := runs.RegisterMedia(ctx, owner, project.ID, "import-second", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", input, json.RawMessage(`{"mediaType":"image/png","sha256":"two"}`))
	if err != nil {
		t.Fatal(err)
	}
	restored, err := projects.Change(ctx, owner, project.ID, "restore", workspace.ChangeInput{BaseRevisionID: updated.RevisionID, Story: project.Story})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.pool.Exec(ctx, `UPDATE project_revisions SET media_parent_id=$2 WHERE id=$1`, restored.RevisionID, project.RevisionID); err != nil {
		t.Fatal(err)
	}
	media, err = runs.ProjectMedia(ctx, owner, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range media {
		if job.ID == second.ID {
			t.Fatal("restored branch inherited reverted media")
		}
	}
	if len(media) != 1 || media[0].ID != first.ID {
		t.Fatalf("restored media=%+v", media)
	}
	if _, err = runs.ProjectMedia(ctx, "foreign-owner", project.ID); err == nil {
		t.Fatal("foreign owner read media")
	}
}

// TestInheritedArtReferencesStaySelectable verifies catalog and selected images survive text revisions.
func TestInheritedArtReferencesStaySelectable(t *testing.T) {
	ctx, _, runs, projects, owner, project := runtimeFixture(t)
	input := d.GenerationInput{Mode: d.Image, InputRevisionID: project.RevisionID, AssetID: "hero", AssetKind: "character", AssetName: "主角"}
	image, err := runs.RegisterMedia(ctx, owner, project.ID, "hero-import", "cccccccccccccccccccccccccccccccc", input, json.RawMessage(`{"mediaType":"image/png","sha256":"hero"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = runs.SelectAssetImage(ctx, owner, project.ID, "hero", image.ID); err != nil {
		t.Fatal(err)
	}
	updated, err := projects.Change(ctx, owner, project.ID, "edit", workspace.ChangeInput{BaseRevisionID: project.RevisionID, Story: json.RawMessage(`{"start":{"ending":true,"title":"changed"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	links, err := runs.AssetLinks(ctx, owner, project.ID)
	if err != nil || len(links) != 1 || !links[0].Outdated {
		t.Fatalf("inherited asset missing: %+v %v", links, err)
	}
	selected, err := runs.AssetSelections(ctx, owner, project.ID)
	if err != nil || selected["hero"] != image.ID {
		t.Fatalf("inherited selection missing: %+v %v", selected, err)
	}
	if err = runs.SelectAssetImage(ctx, owner, project.ID, "hero", image.ID); err != nil {
		t.Fatalf("inherited image not selectable: %v", err)
	}
	job, err := runs.GenerateAssetVersion(ctx, owner, project.ID, "hero", image.ID, "new-version", "a new portrait")
	if err != nil {
		t.Fatalf("inherited import cannot regenerate: %v", err)
	}
	if job.InputRevisionID != updated.RevisionID {
		t.Fatal("new asset incorrectly bound to old story")
	}
}
