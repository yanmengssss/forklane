package mcptransport

import (
	"strings"
	"testing"

	"server-greate/internal/service/workspace"
)

// TestLayoutRoundTrip exercises the actual JSON schema seen by external MCP clients.
func TestLayoutRoundTrip(t *testing.T) {
	h := NewHandler(Dependencies{Access: &testAccess{}, Projects: workspace.New(&projectRepository{})})
	const prefix = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"update_layout","arguments":{"projectId":"alice-project","baseLayoutVersion":1,"idempotencyKey":"layout","positions":`
	for _, tc := range []struct {
		points string
		valid  bool
	}{
		{`{"start":{"x":0,"y":-12.5}}`, true},
		{`{"start":{"y":2}}`, false},
		{`[0,12]`, false},
	} {
		got := request(t, h, "alice", prefix+tc.points+"}}}")
		ok := strings.Contains(got.Body.String(), `"positions":{"start":{"x":0,"y":-12.5}}`)
		if ok != tc.valid {
			t.Fatalf("points %s: %s", tc.points, got.Body.String())
		}
	}
	got := request(t, h, "alice", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_project_context","arguments":{"projectId":"alice-project","includeStory":true}}}`)
	if !strings.Contains(got.Body.String(), `"layoutVersion"`) || !strings.Contains(got.Body.String(), `"positions"`) {
		t.Fatal(got.Body.String())
	}
}
