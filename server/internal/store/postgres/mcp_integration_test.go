package postgres

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"server-greate/internal/adapters/baseserver"
	"server-greate/internal/config"
	rd "server-greate/internal/domain/runtime"
	"server-greate/internal/testoss"
	"testing"

	mediafiles "server-greate/internal/adapters/media"
	"server-greate/internal/app"
	"server-greate/internal/mcptransport"
	"server-greate/internal/pipeline"
	"server-greate/internal/service/access"
	"server-greate/internal/service/artifact"
	"server-greate/internal/service/bundle"
	"server-greate/internal/service/creative"
	exports "server-greate/internal/service/export"
	"server-greate/internal/service/mediaimport"
)

// TestMCPDatabaseWorkflow exercises actual protocol tools and bearer downloads against isolated PostgreSQL data.
func TestMCPDatabaseWorkflow(t *testing.T) {
	ctx, repo, runs, projects, owner, p := runtimeFixture(t)
	migration, err := os.ReadFile("../../../migrations/009_mcp_access.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	credentials := access.New(NewAccess(repo.pool))
	connection, err := credentials.Create(ctx, owner, "integration")
	if err != nil {
		t.Fatal(err)
	}
	store := testoss.New(t)
	base, bucket := store.Client(), "bucket"
	if os.Getenv("FORKLANE_TEST_LIVE_OSS") == "1" {
		cfg, err := config.Load()
		if err != nil || cfg.Storage.Validate() != nil {
			t.Fatal("missing live storage configuration")
		}
		base, bucket = baseserver.NewStorage(cfg.Storage), cfg.Storage.Bucket
	}
	files, err := mediafiles.NewFiles(base, bucket)
	if err != nil {
		t.Fatal(err)
	}
	exportFiles, err := mediafiles.NewExportFiles(base, bucket)
	if err != nil {
		t.Fatal(err)
	}
	docs := creative.New(NewCreative(repo.pool), projects)
	artifacts := artifact.New(files)
	exportService := exports.New(projects, runs, artifacts, exportFiles)
	bundles := bundle.New(projects, docs, runs, files, NewBundles(repo.pool))
	imports := mediaimport.New(projects, runs, files)
	mcp := mcptransport.NewHandler(mcptransport.Dependencies{Access: credentials, Projects: projects, Runtime: runs, Creative: docs, Exports: exportService, Bundles: bundles, MediaImport: imports, Artifacts: artifacts})
	router := app.NewRouter(app.Dependencies{Projects: projects, Runtime: runs, Access: credentials, Creative: docs, Exports: exportService, Bundles: bundles, MediaImport: imports, Artifacts: artifacts, MCP: mcp})
	// call sends a real legacy-compatible JSON-RPC request and rejects protocol or business errors.
	call := func(method string, params any) map[string]json.RawMessage {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		req := httptest.NewRequest(http.MethodPost, "http://localhost/mcp", bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+connection.Token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("MCP-Protocol-Version", "2025-06-18")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		var envelope struct {
			Result map[string]json.RawMessage `json:"result"`
			Error  json.RawMessage            `json:"error"`
		}
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &envelope) != nil || len(envelope.Error) > 0 || string(envelope.Result["isError"]) == "true" {
			t.Fatalf("MCP %s failed: HTTP %d %s", method, response.Code, response.Body.String())
		}
		return envelope.Result
	}
	call("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "integration", "version": "1"}})
	call("tools/list", map[string]any{})
	// readRules obtains live stage instructions before submitting a creative tool.
	readRules := func(kind string) string {
		t.Helper()
		result := call("tools/call", map[string]any{"name": "get_creative_rules", "arguments": map[string]any{"kind": kind}})
		var rules struct {
			Version      string `json:"rulesVersion"`
			Instructions string `json:"instructions"`
		}
		if json.Unmarshal(result["structuredContent"], &rules) != nil || rules.Version == "" || rules.Instructions == "" {
			t.Fatalf("missing rules for %s", kind)
		}
		return rules.Version
	}
	call("tools/call", map[string]any{"name": "save_deliverable", "arguments": map[string]any{"rulesVersion": readRules("story-planning"), "projectId": p.ID, "baseRevisionId": p.RevisionID, "idempotencyKey": "plan", "kind": "story-planning", "content": map[string]any{"title": "Portable plan"}}})
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	registered := call("tools/call", map[string]any{"name": "register_media", "arguments": map[string]any{"projectId": p.ID, "baseRevisionId": p.RevisionID, "idempotencyKey": "cover", "media": map[string]any{"mode": "image", "nodeId": "start"}, "dataBase64": base64.StdEncoding.EncodeToString(buffer.Bytes())}})
	var uploaded struct {
		Job struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	if err = json.Unmarshal(registered["structuredContent"], &uploaded); err != nil || uploaded.Job.ID == "" {
		t.Fatalf("missing imported image: %s", registered["structuredContent"])
	}
	call("tools/call", map[string]any{"name": "get_media_image", "arguments": map[string]any{"projectId": p.ID, "jobId": uploaded.Job.ID}})
	boardVersion := readRules("storyboarding")
	board := call("tools/call", map[string]any{"name": "save_deliverable", "arguments": map[string]any{"rulesVersion": boardVersion, "projectId": p.ID, "baseRevisionId": p.RevisionID, "idempotencyKey": "board", "kind": "storyboarding", "content": map[string]any{"nodeBoards": map[string]any{"start": map[string]any{"shots": []map[string]any{{"shotId": "01"}}}}}}})
	var saved struct {
		Deliverable struct {
			ID string `json:"id"`
		} `json:"deliverable"`
	}
	_ = json.Unmarshal(board["structuredContent"], &saved)
	generated := call("tools/call", map[string]any{"name": "generate_image", "arguments": map[string]any{"rulesVersion": boardVersion, "projectId": p.ID, "inputRevisionId": p.RevisionID, "idempotencyKey": "generate", "sourceDeliverableId": saved.Deliverable.ID, "nodeId": "start", "shotId": "01", "batchId": "mcp-test", "prompt": "test image", "durationSeconds": 4}})
	var queued struct {
		Job struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	_ = json.Unmarshal(generated["structuredContent"], &queued)
	worker := pipeline.New(repo, nil, nil)
	worker.SetMedia(pipeline.MediaWork{Images: mediafiles.SimulatedImageGenerator{}, Files: files, Jobs: repo, Videos: mediafiles.NewVideoRenderer()})
	if worked, err := worker.RunOnce(ctx); err != nil || !worked {
		t.Fatalf("media worker failed: %v", err)
	}
	completed := call("tools/call", map[string]any{"name": "get_job", "arguments": map[string]any{"projectId": p.ID, "jobId": queued.Job.ID}})
	var finished struct {
		Job struct {
			Status string `json:"status"`
			Result struct {
				ObjectKey string
				Simulated bool `json:"simulated"`
			} `json:"result"`
		} `json:"job"`
	}
	_ = json.Unmarshal(completed["structuredContent"], &finished)
	if finished.Job.Status != "succeeded" || finished.Job.Result.ObjectKey == "" || !finished.Job.Result.Simulated {
		t.Fatalf("image did not finish honestly: %s", completed["structuredContent"])
	}
	if os.Getenv("FORKLANE_TEST_LIVE_OSS") == "1" && os.Getenv("FORKLANE_TEST_VIDEO_RENDER") == "1" {
		video, err := runs.Generate(ctx, owner, p.ID, "oss-video", rd.GenerationInput{Mode: rd.Video, NodeID: "start", ImageJobIDs: []string{queued.Job.ID}, SecondsPerImage: 2})
		if err != nil {
			t.Fatal(err)
		}
		if worked, err := worker.RunOnce(ctx); err != nil || !worked {
			t.Fatalf("video worker failed: %v", err)
		}
		clip, err := runs.Job(ctx, owner, p.ID, video.ID)
		if err != nil || clip.Status != rd.Succeeded {
			t.Fatalf("video failed: %v %s", err, clip.Error)
		}
		request := httptest.NewRequest(http.MethodGet, "http://localhost/api/v1/projects/"+p.ID+"/generation-runs/"+clip.ID+"/file", nil)
		request.Header.Set("Authorization", "Bearer "+connection.Token)
		request.Header.Set("Range", "bytes=4-7")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, request)
		if rec.Code != 206 || rec.Body.String() != "ftyp" {
			t.Fatalf("OSS video range returned %d (%d bytes)", rec.Code, rec.Body.Len())
		}
		t.Log("FFmpeg and signed OSS video range passed")
	}
	call("tools/call", map[string]any{"name": "export_project", "arguments": map[string]any{"projectId": p.ID, "revisionId": p.RevisionID, "format": "html"}})
	req := httptest.NewRequest(http.MethodGet, "http://localhost/api/v1/projects/"+p.ID+"/bundle", nil)
	req.Header.Set("Authorization", "Bearer "+connection.Token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != 200 || !bytes.Contains(response.Body.Bytes(), []byte(`"forklane-project"`)) {
		t.Fatalf("bearer bundle download failed %d %s", response.Code, response.Body.String())
	}
	if err = credentials.Revoke(ctx, owner, connection.Credential.ID); err != nil {
		t.Fatal(err)
	}
	revoked := httptest.NewRecorder()
	router.ServeHTTP(revoked, req)
	if revoked.Code != 401 {
		t.Fatalf("revoked credential still downloaded: %d", revoked.Code)
	}
}
