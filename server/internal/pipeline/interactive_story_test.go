package pipeline

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestValidateInteractiveStory rejects linear and cosmetic choices in generated graphs.
func TestValidateInteractiveStory(t *testing.T) {
	ending := `"end_a":{"title":"甲","ending":"甲"},"end_b":{"title":"乙","ending":"乙"}`
	for _, test := range []struct {
		name, choices, expected string
	}{
		{"single", `[{"id":"a","text":"继续","next":"end_a"}]`, "at least two player choices"},
		{"same_target", `[{"id":"a","text":"一","next":"end_a"},{"id":"b","text":"二","next":"end_a"}]`, "distinct, named choice destinations"},
		{"distinct", `[{"id":"a","text":"一","next":"end_a"},{"id":"b","text":"二","next":"end_b"}]`, ""},
	} {
		raw := json.RawMessage(`{"start":{"title":"开场","choices":` + test.choices + `},` + ending + `}`)
		err := validateInteractiveStory(raw, 0)
		if test.expected == "" && err != nil || test.expected != "" && (err == nil || !strings.Contains(err.Error(), test.expected)) {
			t.Fatalf("%s: unexpected error %v", test.name, err)
		}
	}
}

// TestValidateInteractiveStoryChecksWholeGraphBalance rejects repetitive binary choices, few outcomes, and dense merging.
func TestValidateInteractiveStoryChecksWholeGraphBalance(t *testing.T) {
	choice := func(target string) map[string]string { return map[string]string{"text": target, "next": target} }
	decision := func(targets ...string) map[string]any {
		choices := make([]map[string]string, 0, len(targets))
		for _, target := range targets {
			choices = append(choices, choice(target))
		}
		return map[string]any{"choices": choices}
	}
	ending := func(id string) map[string]any { return map[string]any{"ending": id} }
	validate := func(nodes map[string]any) error {
		raw, err := json.Marshal(nodes)
		if err != nil {
			t.Fatal(err)
		}
		return validateInteractiveStory(raw, 0)
	}
	binary := map[string]any{"start": decision("a", "b")}
	for _, id := range []string{"a", "b"} {
		binary[id] = decision(id+"1", id+"2")
		for _, child := range []string{id + "1", id + "2"} {
			binary[child] = decision(child+"x", child+"y")
			binary[child+"x"] = ending(child + "x")
			binary[child+"y"] = ending(child + "y")
		}
	}
	if err := validate(binary); err == nil || !strings.Contains(err.Error(), "three or more choices") {
		t.Fatalf("all-binary graph accepted: %v", err)
	}
	balanced := map[string]any{"start": decision("a", "b", "c"), "a": decision("d", "e", "f"), "b": decision("g", "h"), "c": decision("i", "j")}
	for _, id := range []string{"d", "e", "f", "g", "h", "i", "j"} {
		balanced[id] = decision(id+"1", id+"2")
		balanced[id+"1"] = ending(id + "1")
		balanced[id+"2"] = ending(id + "2")
	}
	if err := validate(balanced); err != nil {
		t.Fatalf("balanced graph rejected: %v", err)
	}
	fewEndings := map[string]any{"start": decision("a", "b", "c"), "a": decision("d", "e", "f"), "b": decision("g", "h"), "c": decision("i", "j"), "end1": ending("end1"), "end2": ending("end2")}
	for _, id := range []string{"d", "e", "f", "g", "h", "i", "j"} {
		fewEndings[id] = decision("end1", "end2")
	}
	if err := validate(fewEndings); err == nil || !strings.Contains(err.Error(), "distinct outcomes") {
		t.Fatalf("few endings accepted: %v", err)
	}
	mergeHeavy := map[string]any{"start": decision("a", "b", "c"), "a": decision("d", "e"), "b": decision("d", "e"), "c": decision("d", "e"), "d": decision("end1", "end2"), "e": decision("end1", "end2"), "end1": ending("end1"), "end2": ending("end2")}
	if err := validate(mergeHeavy); err == nil || !strings.Contains(err.Error(), "shared destinations") {
		t.Fatalf("dense merging accepted: %v", err)
	}
}
