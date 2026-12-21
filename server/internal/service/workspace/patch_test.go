package workspace

import (
	"encoding/json"
	"testing"
)

// TestPatchStoryPreservesUnchangedNodesAndChecksDeletedTargets verifies narrow edits do not drop unrelated content.
func TestPatchStoryPreservesUnchangedNodesAndChecksDeletedTargets(t *testing.T) {
	base := json.RawMessage(`{"start":{"title":"original","choices":[{"id":"c","next":"end","text":"go"}]},"end":{"ending":true,"custom":{"keep":1}}}`)
	changed, err := patchStory(base, map[string]json.RawMessage{"start": json.RawMessage(`{"title":"new","choices":[{"id":"c","next":"end","text":"go"}]}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var nodes map[string]json.RawMessage
	_ = json.Unmarshal(changed, &nodes)
	var old map[string]json.RawMessage
	_ = json.Unmarshal(base, &old)
	if string(nodes["end"]) != string(old["end"]) {
		t.Fatal("untouched node changed")
	}
	if _, err = patchStory(base, nil, []string{"end"}); err == nil {
		t.Fatal("dangling deletion accepted")
	}
	if _, err = patchStory(base, nil, []string{"missing"}); err == nil {
		t.Fatal("missing deletion accepted")
	}
	if _, err = patchStory(base, map[string]json.RawMessage{"start": json.RawMessage(`{"ending":true}`)}, []string{"end"}); err != nil {
		t.Fatal(err)
	}
}
