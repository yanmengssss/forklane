package pipeline

import (
	"encoding/json"
	"strings"
	"testing"

	d "server-greate/internal/domain/runtime"
)

// TestParseChatResultOnlyAllowsSelectedScene verifies structured edits stay inside the trusted selection.
func TestParseChatResultOnlyAllowsSelectedScene(t *testing.T) {
	job := d.Job{InputRevisionID: "revision-1"}
	input := d.SendInput{Context: json.RawMessage(`{"nodeId":"start","scene":{"choices":[{"id":"choice-1","text":"Old"}]}}`)}
	valid := `{"reply":"建议调整开场","proposal":{"nodeId":"start","title":"雨夜","choiceTexts":[{"id":"choice-1","text":"出发"}]}}`
	reply, proposal, story := parseChatResult(valid, job, input)
	if reply != "建议调整开场" || proposal == nil || story != nil || proposal.BaseRevisionID != job.InputRevisionID || proposal.NodeID != "start" {
		t.Fatalf("valid proposal lost: %q %+v", reply, proposal)
	}
	for _, raw := range []string{
		`{"reply":"bad","proposal":{"nodeId":"other","title":"Changed"}}`,
		`{"reply":"bad","proposal":{"nodeId":"start","choiceTexts":[{"id":"missing","text":"Changed"}]}}`,
		`{"reply":"bad","proposal":{"nodeId":"start","title":""}}`,
	} {
		if _, proposal, _ := parseChatResult(raw, job, input); proposal != nil {
			t.Fatalf("invalid proposal accepted: %s", raw)
		}
	}
}

// TestParseChatResultValidatesGeneratedGraph ensures only a complete playable graph can be applied.
func TestParseChatResultValidatesGeneratedGraph(t *testing.T) {
	job := d.Job{InputRevisionID: "revision-1"}
	input := d.SendInput{Context: json.RawMessage(`{"inputRevisionId":"revision-1"}`)}
	valid := `{"reply":"故事已规划","story":{"start":{"title":"出发","lines":["离开家乡"],"choices":[{"text":"留下","next":"home"},{"text":"远行","next":"away"}]},"home":{"title":"留下","ending":"家乡结局"},"away":{"title":"远行","ending":"城市结局"}}}`
	_, proposal, story := parseChatResult(valid, job, input)
	if proposal != nil || story == nil {
		t.Fatalf("valid story rejected: %s", story)
	}
	invalid := `{"reply":"故事已规划","story":{"start":{"choices":[{"text":"走","next":"missing"}]}}}`
	reply, _, story := parseChatResult(invalid, job, input)
	if story != nil || !strings.Contains(reply, "未通过校验") {
		t.Fatalf("invalid story accepted: %s", story)
	}
	singleEnding := `{"reply":"故事已规划","story":{"start":{"choices":[{"text":"走","next":"end"}]},"end":{"ending":"唯一结局"}}}`
	_, _, story = parseChatResult(singleEnding, job, input)
	if story != nil {
		t.Fatalf("single-ending story accepted: %s", story)
	}
}

// TestStoryRequestedKeepsQuestionsAndSelectedEditsOutOfWholeStoryRepair checks retry scope.
func TestStoryRequestedKeepsQuestionsAndSelectedEditsOutOfWholeStoryRepair(t *testing.T) {
	if !storyRequested(d.SendInput{Content: "请生成完整故事", Context: json.RawMessage(`{}`)}) {
		t.Fatal("explicit generation was not recognized")
	}
	if storyRequested(d.SendInput{Content: "如何生成完整故事？", Context: json.RawMessage(`{}`)}) {
		t.Fatal("question would trigger a write retry")
	}
	if storyRequested(d.SendInput{Content: "生成更好的标题", Context: json.RawMessage(`{"nodeId":"start"}`)}) {
		t.Fatal("selected edit would trigger whole story retry")
	}
}
