package mcptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	d "server-greate/internal/domain/creative"
	"server-greate/internal/service/creative"
	"server-greate/internal/service/runtime"
	"server-greate/internal/service/workspace"
	"server-greate/skills"
)

type ruleDocuments struct {
	creative.Repository
	saves int
}

// TestRuleRefresh validates file changes against the same running handler without editing the repository.
func TestRuleRefresh(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "storyboarding")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	deps := Dependencies{Access: &testAccess{}, Skills: skills.Catalog{Source: os.DirFS(root)}}
	h := NewHandler(deps)
	var lastVersion string
	for _, stage := range []struct{ skill, review string }{{"分镜一", "复验一"}, {"分镜二", "复验一"}, {"分镜二", "复验二"}} {
		for file, body := range map[string]string{"SKILL.md": stage.skill, "review.md": stage.review} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		res := callRuleTool(t, h, "get_creative_rules", `{"kind":"storyboarding"}`).StructuredContent
		version := res["rulesVersion"].(string)
		if version == lastVersion || !strings.Contains(res["instructions"].(string), stage.skill+"\n\n"+stage.review) {
			t.Fatal("stale rules served after file update")
		}
		if deps.requireRules(context.Background(), "storyboarding", lastVersion) == nil {
			t.Fatal("old Skill version accepted")
		}
		lastVersion = version
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if deps.requireRules(context.Background(), "storyboarding", lastVersion) == nil {
		t.Fatal("empty local Skill must stop submission")
	}
}

// Get selects a batch source by its fixture ID.
func (r *ruleDocuments) Get(_ context.Context, _, _, id string) (d.Deliverable, error) {
	return d.Deliverable{Kind: id, RevisionID: "r1"}, nil
}

// Save records the number of writes that passed the MCP rule check.
func (r *ruleDocuments) Save(_ context.Context, m creative.Mutation) (d.Deliverable, error) {
	r.saves++
	return m.Document, nil
}

type ruleResponse struct {
	IsError           bool
	Content           []struct{ Text string }
	StructuredContent map[string]any
}

// callRuleTool checks both structured output and text-only clients through actual MCP HTTP requests.
func callRuleTool(t *testing.T, h http.Handler, tool, args string) ruleResponse {
	t.Helper()
	res := request(t, h, "alice", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+args+`}}`)
	var envelope struct{ Result ruleResponse }
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &envelope) != nil || envelope.Result.StructuredContent == nil {
		t.Fatalf("%s: %s", tool, res.Body.String())
	}
	return envelope.Result
}

// TestStageInjection verifies selective context loading, draft guidance and stage-specific version recovery.
func TestStageInjection(t *testing.T) {
	repo := &projectRepository{}
	h := NewHandler(Dependencies{Access: &testAccess{}, Projects: workspace.New(repo)})
	browse := callRuleTool(t, h, "get_project_context", `{"projectId":"alice-project"}`).StructuredContent
	if browse["creativeRules"] != nil || browse["themeInstructions"] != nil {
		t.Fatal("browsing should stay lightweight")
	}
	draft := callRuleTool(t, h, "create_project", `{"story":{},"title":"draft","idempotencyKey":"draft"}`).StructuredContent
	if draft["creativeRules"].(map[string]any)["kind"] != "story-planning" || !strings.Contains(draft["themeInstructions"].(string), "人生副本主题配方") {
		t.Fatal("missing draft guidance")
	}
	for _, kind := range ruleKinds {
		standalone := callRuleTool(t, h, "get_creative_rules", `{"kind":"`+kind+`"}`).StructuredContent
		ctx := callRuleTool(t, h, "get_project_context", `{"projectId":"alice-project","creativeKind":"`+kind+`"}`).StructuredContent
		rules := ctx["creativeRules"].(map[string]any)
		if rules["kind"] != kind || rules["rulesVersion"] != standalone["rulesVersion"] || rules["instructions"] != standalone["instructions"] || ctx["themeInstructions"] != nil {
			t.Fatalf("inconsistent %s", kind)
		}
		body := rules["instructions"].(string)
		if !strings.Contains(body, "name: "+kind) || strings.Contains(body, "互动视频复验记录") != (kind == "storyboarding") {
			t.Fatalf("wrong Skill content for %s", kind)
		}
	}
	invalid := callRuleTool(t, h, "get_project_context", `{"projectId":"alice-project","creativeKind":"unknown"}`)
	if !invalid.IsError || invalid.StructuredContent["reason"] != "invalid_input" {
		t.Fatal("unknown rule accepted")
	}
	patch := `{"projectId":"alice-project","baseRevisionId":"r1","upsertNodes":{"start":{"ending":true}},"idempotencyKey":"patch"`
	blocked := callRuleTool(t, h, "apply_story_changes", patch+`}`)
	version := blocked.StructuredContent["rulesVersion"].(string)
	if !blocked.IsError || repo.changes != 0 || !strings.Contains(blocked.Content[0].Text, version) || !strings.Contains(blocked.Content[0].Text, "name: screenplay") {
		t.Fatal("missing inline instructions or patch prematurely saved")
	}
	retry := callRuleTool(t, h, "apply_story_changes", patch+`,"rulesVersion":"`+version+`"}`)
	if retry.IsError || repo.changes != 1 {
		t.Fatalf("reviewed patch failed: %v", retry.StructuredContent)
	}
}

// TestCreativeWritesRequireMatchingRules prevents stale or wrong-stage submissions before persistence and queueing.
func TestCreativeWritesRequireMatchingRules(t *testing.T) {
	repo, docs := &projectRepository{}, &ruleDocuments{}
	projects := workspace.New(repo)
	h := NewHandler(Dependencies{Access: &testAccess{}, Projects: projects, Creative: creative.New(docs, projects), Runtime: runtime.New(nil, nil)})
	input := `{"projectId":"alice-project","idempotencyKey":"k",`
	media := input + `"inputRevisionId":"r1",`
	save := input + `"baseRevisionId":"r1","kind":"art-direction","content":{"title":"art"}`
	for _, tc := range []struct{ tool, args, kind string }{
		{"create_project", `{"title":"p","story":{"start":{"ending":true}},"idempotencyKey":"k"}`, "screenplay"},
		{"apply_story_changes", input + `"baseRevisionId":"r1","story":{}}`, "screenplay"},
		{"apply_story_changes", input + `"baseRevisionId":"r1","deleteNodeIds":["a"]}`, "screenplay"},
		{"save_deliverable", save + `,"rulesVersion":"art-direction-stale"}`, "art-direction"},
		{"generate_image", media + `"prompt":"face","assetId":"hero"}`, "asset-generation"},
		{"generate_image", media + `"prompt":"shot","nodeId":"start"}`, "storyboarding"},
		{"queue_deliverable_images", media + `"deliverableId":"art-direction"}`, "asset-generation"},
		{"queue_deliverable_images", media + `"deliverableId":"storyboarding"}`, "storyboarding"},
		{"render_node_video", media + `"nodeId":"start","imageJobIds":["a"],"secondsPerImage":4}`, "video-production"},
	} {
		res := callRuleTool(t, h, tc.tool, tc.args)
		if !res.IsError || res.StructuredContent["reason"] != "creative_rules_required" || res.StructuredContent["kind"] != tc.kind {
			t.Fatalf("%s expected %s, got %v", tc.tool, tc.kind, res.StructuredContent["reason"])
		}
	}
	version := callRuleTool(t, h, "get_creative_rules", `{"kind":"screenplay"}`).StructuredContent["rulesVersion"].(string)
	wrong := callRuleTool(t, h, "save_deliverable", save+`,"rulesVersion":"`+version+`"}`)
	if !wrong.IsError || docs.saves != 0 || repo.saved.ID != "" || repo.changes != 0 {
		t.Fatal("unreviewed write reached persistence")
	}
	retry := callRuleTool(t, h, "save_deliverable", save+`,"rulesVersion":"`+wrong.StructuredContent["rulesVersion"].(string)+`"}`)
	if retry.IsError || docs.saves != 1 {
		t.Fatal("reviewed save failed")
	}
}
