package bundle

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"testing"

	d "server-greate/internal/domain/bundle"
	r "server-greate/internal/domain/runtime"
)

// sampleBundle creates a portable fixture with one asset and a referencing storyboard frame.
func sampleBundle(t *testing.T) d.Bundle {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(buffer.Bytes())
	return d.Bundle{Format: d.Format, Version: d.Version, Project: d.Project{Title: "Story", Style: "life_sim", Story: json.RawMessage(`{"start":{"ending":true}}`), Positions: json.RawMessage(`{}`)}, Documents: []d.Document{{ID: "doc", Kind: "storyboarding", Content: json.RawMessage(`{"nodeBoards":{"start":{"shots":[{"shotId":"one"}]}}}`)}}, Media: []d.Media{
		{ID: "asset", Kind: r.Image, Input: r.GenerationInput{AssetID: "hero", AssetKind: "character", AssetName: "Hero"}, DataBase64: encoded},
		{ID: "shot", Kind: r.Image, Input: r.GenerationInput{NodeID: "start", ShotID: "one", BatchID: "batch", DurationSeconds: 4, SourceJobID: "old-chat", SourceDeliverableID: "doc", ReferenceImageJobIDs: []string{"asset"}}, DataBase64: encoded},
	}, Selections: map[string]string{"hero": "asset"}}
}

// TestPrepareRemapsMediaAndPreservesInput checks portable references and immutable caller data.
func TestPrepareRemapsMediaAndPreservesInput(t *testing.T) {
	in := sampleBundle(t)
	m, files, err := prepare(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || len(m.Jobs) != 2 || m.Project.ID == "" {
		t.Fatal("missing imported content")
	}
	var shot r.GenerationInput
	_ = json.Unmarshal(m.Jobs[1].Input, &shot)
	if shot.SourceJobID != "" || shot.SourceDeliverableID != "" || shot.ReferenceImageJobIDs[0] != m.Jobs[0].ID || m.Selections["hero"] != m.Jobs[0].ID {
		t.Fatalf("bad remapping: %+v", shot)
	}
	if in.Media[1].Input.ReferenceImageJobIDs[0] != "asset" {
		t.Fatal("mutated caller bundle")
	}
}

// TestPrepareRejectsInvalidBundles checks malformed references and byte validation before any persistence.
func TestPrepareRejectsInvalidBundles(t *testing.T) {
	for _, scenario := range []string{"format", "duplicate", "reference", "file", "selection", "node", "document"} {
		t.Run(scenario, func(t *testing.T) {
			in := sampleBundle(t)
			switch scenario {
			case "format":
				in.Version = 99
			case "duplicate":
				in.Media[1].ID = in.Media[0].ID
			case "reference":
				in.Media[1].Input.ReferenceImageJobIDs = []string{"missing"}
			case "file":
				in.Media[0].DataBase64 = base64.StdEncoding.EncodeToString([]byte("not an image"))
			case "selection":
				in.Selections["other"] = "asset"
			case "node":
				in.Media[1].Input.NodeID = "foreign"
			case "document":
				in.Documents[0].Content = json.RawMessage(`[]`)
			}
			if _, _, err := prepare(in); err == nil {
				t.Fatal("invalid bundle accepted")
			}
		})
	}
}
