package mcptransport

import (
	"context"
	"encoding/json"
	d "server-greate/internal/domain/creative"
	"strings"
	"testing"
)

// TestRemoteReviewWorksheet ensures a connected agent can review shots without repository access.
func TestRemoteReviewWorksheet(t *testing.T) {
	text, err := (Dependencies{}).creativeInstructions(context.Background(), "storyboarding")
	if err != nil || !strings.Contains(text, "互动视频复验记录") || strings.Contains(text, "](review.md)") {
		t.Fatalf("missing embedded storyboard review worksheet: %v", err)
	}
}

// TestDeliverableSummariesOmitContent verifies routine context calls do not embed entire creative histories.
func TestDeliverableSummariesOmitContent(t *testing.T) {
	items := summarizeDeliverables([]d.Deliverable{{ID: "doc", Kind: "screenplay", Content: json.RawMessage(`{"title":"Script","script":"large content"}`), Outdated: true}})
	if len(items) != 1 || items[0]["id"] != "doc" || items[0]["title"] != "Script" || items[0]["outdated"] != true {
		t.Fatalf("bad summary: %+v", items)
	}
	if _, ok := items[0]["content"]; ok {
		t.Fatal("full document leaked into summary")
	}
}

// TestCreativeRulesDescribeExplicitMCPSubmission prevents obsolete Worker automation promises in the MCP tool contract.
func TestCreativeRulesDescribeExplicitMCPSubmission(t *testing.T) {
	text, err := (Dependencies{}).creativeInstructions(context.Background(), "art-direction")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "自动把 `imagePrompts`") || strings.Contains(text, "聊天 Worker 已接入技能加载") {
		t.Fatal("legacy execution contract remained")
	}
	if !strings.Contains(text, "sourceDeliverableId") || !strings.Contains(text, "save_deliverable") {
		t.Fatal("MCP submission contract absent")
	}
}
