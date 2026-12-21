package mcptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ad "server-greate/internal/domain/access"
	d "server-greate/internal/domain/workspace"
	"server-greate/internal/service/workspace"
)

type testAccess struct{ revoked bool }

// Authenticate resolves test credentials without accepting an owner parameter from tools.
func (a *testAccess) Authenticate(_ context.Context, token string) (string, error) {
	if !a.revoked && (token == "alice" || token == "bob") {
		return token, nil
	}
	return "", ad.ErrUnauthorized
}

type projectRepository struct {
	saved   d.Project
	changes int
}

// Create creates a test project through the same application validation used in production.
func (r *projectRepository) Create(_ context.Context, m workspace.Mutation) (d.Project, error) {
	r.saved = m.Project
	return m.Project, nil
}

// List exposes different owned snapshots to prove transport identity isolation.
func (r *projectRepository) List(_ context.Context, owner string) ([]d.Project, error) {
	return []d.Project{{ID: owner + "-project", Title: owner}}, nil
}

// Get rejects access to the other test account's project.
func (r *projectRepository) Get(_ context.Context, owner, id string) (d.Project, error) {
	if id != owner+"-project" {
		return d.Project{}, d.Fail("not_found", "project not found")
	}
	return d.Project{ID: id, RevisionID: "r1", Story: json.RawMessage(`{}`)}, nil
}

// Change tracks whether invalid tool arguments unexpectedly reach persistence.
func (r *projectRepository) Change(_ context.Context, m workspace.Mutation) (d.Project, error) {
	r.changes++
	return m.Project, nil
}

// Layout satisfies the workspace port for transport tests.
func (r *projectRepository) Layout(_ context.Context, m workspace.Mutation) (d.Project, error) {
	return m.Project, nil
}

// Delete satisfies the workspace port for transport tests.
func (r *projectRepository) Delete(context.Context, string, string) error { return nil }

// Revision reuses ownership checks for historical snapshots.
func (r *projectRepository) Revision(ctx context.Context, owner, id, _ string) (d.Project, error) {
	return r.Get(ctx, owner, id)
}

// Events returns an empty event page in transport tests.
func (r *projectRepository) Events(context.Context, string, string, int64, int) (d.EventPage, error) {
	return d.EventPage{}, nil
}

// request sends one legacy-compatible Streamable HTTP JSON-RPC request.
func request(t *testing.T, h http.Handler, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "http://localhost/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// TestProtocolAuthenticationAndTools verifies handshake, discovery, schema checks, and account isolation.
func TestProtocolAuthenticationAndTools(t *testing.T) {
	access := &testAccess{}
	repo := &projectRepository{}
	h := NewHandler(Dependencies{Access: access, Projects: workspace.New(repo)})
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	if got := request(t, h, "", init); got.Code != 401 {
		t.Fatalf("missing auth %d: %s", got.Code, got.Body.String())
	}
	if got := request(t, h, "alice", init); got.Code != 200 || !strings.Contains(got.Body.String(), `"serverInfo"`) {
		t.Fatalf("initialize %d: %s", got.Code, got.Body.String())
	}
	if got := request(t, h, "alice", `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`); got.Code != 200 || !strings.Contains(got.Body.String(), "apply_story_changes") {
		t.Fatalf("tools/list %d: %s", got.Code, got.Body.String())
	}
	for _, owner := range []string{"alice", "bob"} {
		got := request(t, h, owner, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_projects","arguments":{}}}`)
		if got.Code != 200 || !strings.Contains(got.Body.String(), owner+"-project") {
			t.Fatalf("identity %s: %s", owner, got.Body.String())
		}
	}
	cross := request(t, h, "bob", `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_project_context","arguments":{"projectId":"alice-project"}}}`)
	if !strings.Contains(cross.Body.String(), `"isError":true`) {
		t.Fatalf("cross-account access: %s", cross.Body.String())
	}
	invalid := request(t, h, "alice", `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"apply_story_changes","arguments":{"projectId":"alice-project","story":{}}}}`)
	if !strings.Contains(invalid.Body.String(), `"isError":true`) || repo.changes != 0 {
		t.Fatalf("invalid arguments reached service: %s", invalid.Body.String())
	}
	spoof := request(t, h, "bob", `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_project_context","arguments":{"projectId":"alice-project","ownerId":"alice"}}}`)
	if strings.Contains(spoof.Body.String(), `"result":{"project`) {
		t.Fatal("tool accepted forged owner")
	}
	access.revoked = true
	if got := request(t, h, "alice", init); got.Code != 401 {
		t.Fatalf("revoked auth %d", got.Code)
	}
}
