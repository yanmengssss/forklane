package workspace

import (
	"encoding/json"
	"fmt"
	"testing"
)

// TestKnownSceneFieldsRejectMalformedValues prevents accepted API documents from crashing frontend rendering.
func TestKnownSceneFieldsRejectMalformedValues(t *testing.T) {
	cases := []string{`"lines":null`, `"lines":123`, `"lines":[null]`, `"shots":null`, `"shots":{}`, `"shots":[123]`, `"choices":null`, `"choices":{}`, `"choices":[null]`, `"title":{}`, `"title":null`, `"ending":{}`, `"age":1.5`, `"choices":[{"text":{}}]`, `"choices":[{"next":null}]`, `"choices":[{"requires":{"money":null}}]`, `"choices":[{"effect":{"money":1.5}}]`, `"choices":[{"effect":null}]`}
	for _, fields := range cases {
		t.Run(fields, func(t *testing.T) {
			raw := json.RawMessage(fmt.Sprintf(`{"start":{%s}}`, fields))
			if _, err := NormalizeStory(raw); err == nil {
				t.Fatalf("accepted malformed fields: %s", fields)
			}
		})
	}
}

// TestMissingLinesAreDefaulted preserves draft compatibility without exposing undefined narration to the player.
func TestMissingLinesAreDefaulted(t *testing.T) {
	raw, err := NormalizeStory(json.RawMessage(`{"start":{"ending":true,"extension":{"x":null}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var story map[string]map[string]json.RawMessage
	if err = json.Unmarshal(raw, &story); err != nil {
		t.Fatal(err)
	}
	if string(story["start"]["lines"]) != "[]" || string(story["start"]["extension"]) != `{"x":null}` {
		t.Fatalf("unexpected shape: %s", raw)
	}
}
