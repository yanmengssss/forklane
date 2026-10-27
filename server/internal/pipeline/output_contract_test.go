package pipeline

import (
	"encoding/json"
	"fmt"
	"testing"

	d "server-greate/internal/domain/runtime"
)

// TestChatOutputContractsSelectRoleFormats verifies distinct artifacts and graph requests.
func TestChatOutputContractsSelectRoleFormats(t *testing.T) {
	job := d.Job{InputRevisionID: "rev-1"}
	cases := []struct {
		role, request, field string
	}{
		{"story-planning", "输出故事大纲", "storyBible"},
		{"screenplay", "输出剧本", "storyDraft"},
		{"art-direction", "输出美术设定", "styleGuide"},
		{"storyboarding", "输出分镜", "nodeBoards"},
	}
	for _, item := range cases {
		contract, instruction := chatOutputContract(item.role, d.SendInput{Content: item.request, Context: json.RawMessage(`{}`)}, job)
		if contract.Name != item.role || contract.Validate == nil || instruction == "" || contract.Validate(`{"reply":"ok"}`) == nil {
			t.Fatalf("missing %s contract for %s", item.field, item.role)
		}
	}
	contract, _ := chatOutputContract("story-planning", d.SendInput{Content: "生成完整故事", Context: json.RawMessage(`{}`)}, job)
	if contract.Name != "story" || contract.Validate(`{"reply":"只是说明"}`) == nil {
		t.Fatal("full story did not require a valid graph")
	}
	contract, _ = chatOutputContract("screenplay", d.SendInput{Content: "太短了，扩写，至少要70个节点", Context: json.RawMessage(`{}`)}, job)
	if contract.Name != "story" {
		t.Fatal("whole-project node expansion did not request a story graph")
	}
}

// TestMinimumDecisionNodes reads an explicit node floor without treating an ordinary number as one.
func TestMinimumDecisionNodes(t *testing.T) {
	if got := minimumDecisionNodes("太短了，扩写，至少要70个节点"); got != 70 {
		t.Fatalf("node floor = %d", got)
	}
	if got := minimumDecisionNodes("请写70年代的故事"); got != 0 {
		t.Fatalf("unrequested node floor = %d", got)
	}
	if got := minimumDecisionNodes("至少70个可选择剧情节点"); got != 70 {
		t.Fatalf("choice-node floor = %d", got)
	}
}

// TestStoryContractRejectsTooFewNodes verifies valid graphs still honor the requested minimum.
func TestStoryContractRejectsTooFewNodes(t *testing.T) {
	input := d.SendInput{Content: "扩写剧情，至少4个节点", Context: json.RawMessage(`{}`)}
	contract, _ := chatOutputContract("screenplay", input, d.Job{})
	answer := `{"reply":"完成","story":{"start":{"title":"开场","choices":[{"id":"a","text":"一","next":"end_a"},{"id":"b","text":"二","next":"end_b"}]},"end_a":{"title":"甲","ending":"甲"},"end_b":{"title":"乙","ending":"乙"}}}`
	if err := contract.Validate(answer); err == nil || err.Error() != "story requires at least 4 decision nodes; got 1" {
		t.Fatalf("node floor not enforced: %v", err)
	}
}

// TestRoleDeliverableRequiresMatchingRevision checks the handoff reference cannot drift.
func TestRoleDeliverableRequiresMatchingRevision(t *testing.T) {
	answer := `{"reply":"已整理","sourceRevisionId":"old","assumptions":[],"issues":[],"styleGuide":{"style":"写实"}}`
	if validateRoleDeliverable(answer, []string{"styleGuide"}, "rev-1", "art-direction") == nil {
		t.Fatal("stale revision was accepted")
	}
}

// TestStoryboardContractRequiresTimedSubtitles keeps each generated image tied to playable text and timing.
func TestStoryboardContractRequiresTimedSubtitles(t *testing.T) {
	base := `{"reply":"完成","sourceRevisionId":"rev-1","assumptions":[],"issues":[],"nodeBoards":{"start":{"shots":[{"shotId":"s01","purpose":"开场","visualAction":"海浪拍岸","framing":"远景","imagePrompt":"暴雨中的海岸"%s}]}}}`
	if err := validateRoleDeliverable(fmt.Sprintf(base, ""), []string{"nodeBoards"}, "rev-1", "storyboarding"); err == nil {
		t.Fatal("storyboard without subtitle and duration passed")
	}
	if err := validateRoleDeliverable(fmt.Sprintf(base, `,"subtitle":"暴雨将至","durationSeconds":3`), []string{"nodeBoards"}, "rev-1", "storyboarding"); err != nil {
		t.Fatalf("timed subtitle was rejected: %v", err)
	}
}

// TestRoleDeliverableRejectsPlaceholderSections checks nested records, not only top-level keys.
func TestRoleDeliverableRejectsPlaceholderSections(t *testing.T) {
	answer := `{"reply":"已整理","sourceRevisionId":"rev-1","assumptions":[],"issues":[],"storyBible":{"theme":"抉择"},"characters":["人物"],"beats":[{"id":"beat"}],"branchPlan":[{"id":"start"}],"endingGoals":[{"id":"end"}]}`
	fields := []string{"storyBible", "characters", "beats", "branchPlan", "endingGoals"}
	if validateRoleDeliverable(answer, fields, "rev-1", "story-planning") == nil {
		t.Fatal("placeholder character string passed structural validation")
	}
}
