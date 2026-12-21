package pipeline

import (
	"encoding/json"
	"strings"
	"testing"

	d "server-greate/internal/domain/runtime"
)

func TestExtractStyleAnchor(t *testing.T) {
	raw := json.RawMessage(`{"styleGuide":{"styleAnchor":"Visual novel cinematic illustration, clean ink linework, warm muted palette."}}`)
	got := extractStyleAnchor(raw)
	if got != "Visual novel cinematic illustration, clean ink linework, warm muted palette." {
		t.Fatalf("unexpected styleAnchor: %q", got)
	}
	if empty := extractStyleAnchor(json.RawMessage(`{"styleGuide":{"palette":"warm"}}`)); empty != "" {
		t.Fatalf("expected empty anchor when field absent, got %q", empty)
	}
}

func TestComposeImagePromptInjectsReferenceOrderAndStyleAnchor(t *testing.T) {
	charInput, _ := json.Marshal(d.GenerationInput{AssetID: "char-lin", AssetKind: "character", AssetName: "林夏"})
	locInput, _ := json.Marshal(d.GenerationInput{AssetID: "loc-alley", AssetKind: "location", AssetName: "老街巷口"})
	refs := []referenceDescriptor{
		describeReferenceJob(1, d.Job{ID: "j1", Input: charInput}, false),
		describeReferenceJob(2, d.Job{ID: "j2", Input: locInput}, false),
	}
	out := composeImagePrompt("Medium shot of Lin looking back in the rain.", "Clean anime cel-shading, 16:9.", refs)
	for _, want := range []string{
		`Image 1: Character reference for "林夏"`,
		`do NOT copy any plain studio background`,
		`Image 2: Location reference for "老街巷口"`,
		`[STYLE ANCHOR]`,
		`Clean anime cel-shading, 16:9.`,
		`Medium shot of Lin looking back in the rain.`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected prompt to contain %q, got:\n%s", want, out)
		}
	}
}

func TestComposeImagePromptRefinementModeAndDedup(t *testing.T) {
	charInput, _ := json.Marshal(d.GenerationInput{AssetID: "char-lin", AssetKind: "character", AssetName: "林夏"})
	refs := []referenceDescriptor{
		describeReferenceJob(1, d.Job{ID: "shot-1"}, true),
		describeReferenceJob(2, d.Job{ID: "asset-1", Input: charInput}, false),
	}
	raw := "[STYLE ANCHOR]\nClean cel-shading.\nFix jacket color to match reference."
	out := composeImagePrompt(raw, "Clean cel-shading.", refs)
	if !strings.Contains(out, "Image 1: Existing storyboard frame to refine") {
		t.Fatalf("expected base shot instruction, got:\n%s", out)
	}
	if !strings.Contains(out, "Strict refinement rule:") {
		t.Fatalf("expected strict refinement rule, got:\n%s", out)
	}
	if strings.Count(out, "[STYLE ANCHOR]") != 1 {
		t.Fatalf("expected no duplicate style anchor, got:\n%s", out)
	}
}

func TestComposeImagePromptNoOpWithoutRefsOrAnchor(t *testing.T) {
	raw := "A quiet lantern-lit street."
	if got := composeImagePrompt(raw, "", nil); got != raw {
		t.Fatalf("expected raw prompt unchanged, got %q", got)
	}
}
