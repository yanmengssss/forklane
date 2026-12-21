package creative

import (
	"encoding/json"
	"testing"
)

// TestCreativeContentBoundary rejects unsupported kinds and non-object creative payloads.
func TestCreativeContentBoundary(t *testing.T) {
	for _, test := range []struct {
		kind, body string
		valid      bool
	}{
		{"story-planning", `{"summary":"story"}`, true},
		{"storyboarding", `{"nodeBoards":{}}`, true},
		{"unknown", `{"summary":"story"}`, false},
		{"screenplay", `[]`, false},
		{"screenplay", `null`, false},
		{"screenplay", `{}`, false},
		{"screenplay", `{"title":7}`, false},
	} {
		if err := ValidateContent(test.kind, json.RawMessage(test.body)); (err == nil) != test.valid {
			t.Fatalf("%s %s: %v", test.kind, test.body, err)
		}
	}
}
