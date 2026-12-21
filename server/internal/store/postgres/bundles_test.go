package postgres

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"server-greate/internal/testoss"
	"testing"

	filesadapter "server-greate/internal/adapters/media"
	r "server-greate/internal/domain/runtime"
	bundleservice "server-greate/internal/service/bundle"
	"server-greate/internal/service/creative"
	"server-greate/internal/service/mediaimport"
)

// TestBundleRoundTripImportsMediaAndDocuments checks durable backup, remapping, retry safety and owner isolation.
func TestBundleRoundTripImportsMediaAndDocuments(t *testing.T) {
	ctx, repo, runs, projects, owner, p := runtimeFixture(t)
	files, err := filesadapter.NewFiles(testoss.New(t).Client(), "bucket")
	if err != nil {
		t.Fatal(err)
	}
	documents := creative.New(NewCreative(repo.pool), projects)
	_, err = documents.Save(ctx, owner, p.ID, "plan", creative.SaveInput{BaseRevisionID: p.RevisionID, Kind: "story-planning", Content: json.RawMessage(`{"title":"A plan"}`)})
	if err != nil {
		t.Fatal(err)
	}
	var imageBytes bytes.Buffer
	if err = png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	imports := mediaimport.New(projects, runs, files)
	input := mediaimport.Input{BaseRevisionID: p.RevisionID, Media: r.GenerationInput{Mode: r.Image, Prompt: "reference"}, DataBase64: base64.StdEncoding.EncodeToString(imageBytes.Bytes())}
	asset, err := imports.Import(ctx, owner, p.ID, "upload", input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := imports.Import(ctx, owner, p.ID, "upload", input)
	if err != nil || again.ID != asset.ID {
		t.Fatalf("upload replay failed %v", err)
	}
	link, err := runs.MarkAssetImage(ctx, owner, p.ID, asset.ID, "character", "Hero")
	if err != nil {
		t.Fatal(err)
	}
	if err = runs.SelectAssetImage(ctx, owner, p.ID, link.AssetID, asset.ID); err != nil {
		t.Fatal(err)
	}
	service := bundleservice.New(projects, documents, runs, files, NewBundles(repo.pool))
	bundle, err := service.Export(ctx, owner, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Media) != 1 || len(bundle.Documents) != 1 || bundle.Selections[link.AssetID] != asset.ID || bundle.Media[0].Input.AssetName != "Hero" {
		t.Fatalf("incomplete bundle %+v", bundle)
	}
	bundle.Media[0].Outdated = true
	imported, err := service.Import(ctx, owner, "bundle", bundle)
	if err != nil {
		t.Fatal(err)
	}
	if imported.ID == p.ID || imported.RevisionID == p.RevisionID {
		t.Fatal("import overwrote original identity")
	}
	replay, err := service.Import(ctx, owner, "bundle", bundle)
	if err != nil || replay.ID != imported.ID {
		t.Fatalf("import replay failed %v", err)
	}
	items, err := runs.ProjectMedia(ctx, owner, imported.ID)
	if err != nil || len(items) != 1 || items[0].ID == asset.ID {
		t.Fatalf("media remap failed %+v %v", items, err)
	}
	reader, _, err := files.Open(ctx, items[0])
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	selected, err := runs.AssetSelections(ctx, owner, imported.ID)
	if err != nil || selected[link.AssetID] != items[0].ID {
		t.Fatalf("selection remap failed %v", err)
	}
	docs, err := documents.List(ctx, owner, imported.ID)
	if err != nil || len(docs) != 1 || docs[0].Source != "imported" {
		t.Fatalf("documents lost %+v %v", docs, err)
	}
	if _, err = service.Export(ctx, "foreign", p.ID); err == nil {
		t.Fatal("foreign backup permitted")
	}
	second, err := service.Export(ctx, owner, imported.ID)
	if err != nil || !second.Media[0].Outdated {
		t.Fatalf("re-export lost stale flag: %v", err)
	}
	bundle.Project.Title = "different"
	if _, err = service.Import(ctx, owner, "bundle", bundle); err == nil {
		t.Fatal("conflicting retry accepted")
	}
}
