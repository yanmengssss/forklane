package workspace

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// TestLegacySampleRoundTrip verifies all legacy content survives except newly assigned choice identifiers.
func TestLegacySampleRoundTrip(t *testing.T) {
	raw, err := os.ReadFile("testdata/legacy-story.json")
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := NormalizeStory(raw)
	if err != nil {
		t.Fatal(err)
	}
	var before, after map[string]map[string]any
	if err = json.Unmarshal(raw, &before); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(normalized, &after); err != nil {
		t.Fatal(err)
	}
	if len(after) != 16 {
		t.Fatalf("expected 16 sample nodes, got %d", len(after))
	}
	for _, node := range after {
		if choices, ok := node["choices"].([]any); ok {
			for _, value := range choices {
				choice := value.(map[string]any)
				if choice["id"] == "" {
					t.Fatal("missing stable choice id")
				}
				delete(choice, "id")
			}
		}
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("sample fields changed during normalization")
	}
	report := ValidateStory(normalized)
	if !report.Valid || !report.Complete {
		t.Fatalf("sample structure invalid: %+v", report)
	}
}

// TestNormalizePreservesUnknownFieldsAndChoiceIdentity checks unknown scene fields and stable choice identifiers survive normalization.
func TestNormalizePreservesUnknownFieldsAndChoiceIdentity(t *testing.T) {
	raw := json.RawMessage(`{"start":{"custom":{"nested":[1,2]},"choices":[{"text":"go","next":"end","effect":{"money":-1}}]},"end":{"ending":"done"}}`)
	first, err := NormalizeStory(raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NormalizeStory(first)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("normalization changed stable identifiers")
	}
	var nodes map[string]map[string]json.RawMessage
	json.Unmarshal(first, &nodes)
	if string(nodes["start"]["custom"]) != `{"nested":[1,2]}` {
		t.Fatal("unknown scene data lost")
	}
	if report := ValidateStory(first); !report.Valid || !report.Complete {
		t.Fatalf("unexpected validation: %+v", report)
	}
}

// TestGraphFailures checks cycles, dangling targets, invalid ending exits and unreachable nodes.
func TestGraphFailures(t *testing.T) {
	for _, test := range []struct{ name, story, code string }{
		{"cycle", `{"start":{"choices":[{"next":"start"}]}}`, "cycle"},
		{"dangling", `{"start":{"choices":[{"next":"missing"}]}}`, "missing_target"},
		{"ending", `{"start":{"ending":true,"choices":[{"next":"start"}]}}`, "ending_has_exit"},
		{"unreachable", `{"start":{"ending":true},"other":{"ending":true}}`, "unreachable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := ValidateStory(json.RawMessage(test.story))
			for _, issue := range v.Issues {
				if issue.Code == test.code {
					return
				}
			}
			t.Fatalf("missing %s: %+v", test.code, v)
		})
	}
}

// TestUnsupportedConditionsAreExplicitlyIncomplete ensures unknown expression formats cannot claim complete validation.
func TestUnsupportedConditionsAreExplicitlyIncomplete(t *testing.T) {
	v := ValidateStory(json.RawMessage(`{"start":{"choices":[{"next":"end","conditions":{"money":7}}]},"end":{"ending":true}}`))
	if !v.Valid || v.Complete {
		t.Fatalf("conditional graph cannot claim complete: %+v", v)
	}
}

// TestCyclesCannotBeSaved verifies cyclic stories are rejected while unfinished target references remain editable.
func TestCyclesCannotBeSaved(t *testing.T) {
	if _, err := NormalizeStory(json.RawMessage(`{"start":{"choices":[{"next":"start"}]}}`)); err == nil {
		t.Fatal("cycle was accepted")
	}
	if _, err := NormalizeStory(json.RawMessage(`{"start":{"choices":[{"next":"missing"}]}}`)); err != nil {
		t.Fatal(err)
	}
}

// TestStateDeadlockAndExhaustion distinguishes known failures from bounded analysis that could not finish.
func TestStateDeadlockAndExhaustion(t *testing.T) {
	raw := json.RawMessage(`{"start":{"choices":[{"next":"end","requires":{"money":7}}]},"end":{"ending":true}}`)
	v := ValidateStory(raw)
	if v.Valid || !v.Complete || v.Issues[0].Code != "state_deadlock" {
		t.Fatalf("missing deadlock: %+v", v)
	}
	v = validateStates(json.RawMessage(`{"start":{"choices":[{"next":"end"}]},"end":{"ending":true}}`), 1)
	if v.Complete || v.Issues[0].Code != "state_limit" {
		t.Fatalf("missing exhaustion: %+v", v)
	}
}

// TestChoiceEffectsClampAndConditionsUseOldState verifies the legacy player state contract at its boundaries.
func TestChoiceEffectsClampAndConditionsUseOldState(t *testing.T) {
	old := [4]int{3, 1, 3, 3}
	next, ok := stepChoice(old, stateChoice{Requires: map[string]int{"money": 3}, Effect: map[string]int{"money": -99, "skill": 99}})
	if !ok || next != [4]int{0, 7, 3, 3} || old != [4]int{3, 1, 3, 3} {
		t.Fatalf("bad state transition: %v %v", next, ok)
	}
	_, ok = stepChoice(old, stateChoice{Requires: map[string]int{"skill": 2}, Effect: map[string]int{"skill": 7}})
	if ok {
		t.Fatal("effect incorrectly satisfied an unmet precondition")
	}
}
