package pipeline

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestValidateMediaScopeRequiresMultishotCoverage protects selected and whole-project media requests.
func TestValidateMediaScopeRequiresMultishotCoverage(t *testing.T) {
	story := map[string]json.RawMessage{"start": json.RawMessage(`{}`), "end": json.RawMessage(`{}`)}
	checks := []struct {
		name, answer string
		scope        mediaScope
		wantError    string
	}{
		{"single shot", `{"nodeBoards":{"start":{"shots":[{"shotId":"a"}]}}}`, mediaScope{Scope: "node", NodeID: "start"}, "at least two shots"},
		{"other node", `{"nodeBoards":{"end":{"shots":[{"shotId":"a"},{"shotId":"b"}]}}}`, mediaScope{Scope: "node", NodeID: "start"}, "outside the selected scope"},
		{"partial project", `{"nodeBoards":{"start":{"shots":[{"shotId":"a"},{"shotId":"b"}]}}}`, mediaScope{Scope: "all"}, "missing from the requested scope"},
		{"complete project", `{"nodeBoards":{"start":{"shots":[{"shotId":"a"},{"shotId":"b"}]},"end":{"shots":[{"shotId":"a"},{"shotId":"b"}]}}}`, mediaScope{Scope: "all"}, ""},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			err := validateMediaScope(check.answer, "storyboarding", check.scope, story)
			if check.wantError == "" && err != nil || check.wantError != "" && (err == nil || !strings.Contains(err.Error(), check.wantError)) {
				t.Fatalf("unexpected coverage result: %v", err)
			}
		})
	}
}

// TestValidateVideoScopeRequiresOnePlanPerNode rejects a single video masquerading as a whole work.
func TestValidateVideoScopeRequiresOnePlanPerNode(t *testing.T) {
	story := map[string]json.RawMessage{"start": json.RawMessage(`{}`), "end": json.RawMessage(`{}`)}
	answer := `{"videoPlans":[{"assetId":"v-start","nodeId":"start","imageJobIds":["a","b"],"secondsPerImage":2}]}`
	if err := validateMediaScope(answer, "video-production", mediaScope{Scope: "all"}, story); err == nil {
		t.Fatal("partial video output covered the whole project")
	}
}

// TestValidateVideoScopeRequiresMultipleImages rejects a single-frame node video.
func TestValidateVideoScopeRequiresMultipleImages(t *testing.T) {
	story := map[string]json.RawMessage{"start": json.RawMessage(`{}`)}
	answer := `{"videoPlans":[{"assetId":"v-start","nodeId":"start","imageJobIds":["a"],"secondsPerImage":2}]}`
	if err := validateMediaScope(answer, "video-production", mediaScope{Scope: "node", NodeID: "start"}, story); err == nil || !strings.Contains(err.Error(), "at least two source images") {
		t.Fatalf("single-frame video passed: %v", err)
	}
}
