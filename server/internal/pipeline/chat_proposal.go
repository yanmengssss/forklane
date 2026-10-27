package pipeline

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	d "server-greate/internal/domain/runtime"
	workspace "server-greate/internal/domain/workspace"
)

var minimumNodesPattern = regexp.MustCompile(`(?:至少要?|不少于)\s*(\d+)\s*个?(?:可选择|选择)?(?:剧情)?节点`)

// minimumDecisionNodes reads an explicit choice-node lower bound from a whole-story request.
func minimumDecisionNodes(content string) int {
	match := minimumNodesPattern.FindStringSubmatch(content)
	if len(match) < 2 {
		return 0
	}
	minimum, _ := strconv.Atoi(match[1])
	return minimum
}

type choiceText struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type sceneProposal struct {
	BaseRevisionID string       `json:"baseRevisionId"`
	NodeID         string       `json:"nodeId"`
	Title          *string      `json:"title,omitempty"`
	Lines          *[]string    `json:"lines,omitempty"`
	ChoiceTexts    []choiceText `json:"choiceTexts,omitempty"`
}

// storyRequested recognizes explicit whole-project creation requests eligible for one format repair.
func storyRequested(input d.SendInput) bool {
	var scope struct {
		NodeID string `json:"nodeId"`
	}
	if json.Unmarshal(input.Context, &scope) != nil || scope.NodeID != "" {
		return false
	}
	content := strings.TrimSpace(input.Content)
	for _, question := range []string{"如何", "怎么", "是否", "能不能", "可以吗"} {
		if strings.HasPrefix(content, question) {
			return false
		}
	}
	for _, intent := range []string{"写入画布", "改写故事", "扩写剧情"} {
		if strings.Contains(content, intent) {
			return true
		}
	}
	if strings.Contains(content, "扩写") && strings.Contains(content, "节点") {
		return true
	}
	if strings.Contains(content, "大纲") || strings.Contains(content, "规划") {
		return false
	}
	for _, action := range []string{"生成", "创作", "写", "制作"} {
		if strings.Contains(content, action) {
			for _, subject := range []string{"故事", "剧情", "互动影游", "画布"} {
				if strings.Contains(content, subject) {
					return true
				}
			}
		}
	}
	return false
}

// parseChatResult accepts bounded structured replies and validates complete story graphs.
func parseChatResult(answer string, job d.Job, input d.SendInput) (string, *sceneProposal, json.RawMessage) {
	plain := strings.TrimSpace(answer)
	candidate := plain
	if strings.HasPrefix(candidate, "```json") {
		candidate = strings.TrimPrefix(candidate, "```json")
		candidate = strings.TrimSuffix(strings.TrimSpace(candidate), "```")
	}
	var envelope struct {
		Reply    string          `json:"reply"`
		Proposal *sceneProposal  `json:"proposal"`
		Story    json.RawMessage `json:"story"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(candidate)), &envelope) != nil || strings.TrimSpace(envelope.Reply) == "" {
		return plain, nil, nil
	}
	reply := strings.TrimSpace(envelope.Reply)
	var context struct {
		NodeID string `json:"nodeId"`
		Scene  struct {
			Choices []choiceText `json:"choices"`
		} `json:"scene"`
	}
	if json.Unmarshal(input.Context, &context) != nil {
		return reply, nil, nil
	}
	if len(envelope.Story) > 0 {
		story, err := workspace.NormalizeStory(envelope.Story)
		if err == nil && workspace.ValidateStory(story).Valid && hasMultipleEndings(story) && validateInteractiveStory(story, 0) == nil {
			return reply, nil, story
		}
		return reply + "\n\n剧情结构未通过校验，画布没有更新。请让我重新生成。", nil, nil
	}
	if context.NodeID == "" || envelope.Proposal == nil {
		return reply, nil, nil
	}
	p := envelope.Proposal
	if p.NodeID != context.NodeID || p.Title == nil && p.Lines == nil && len(p.ChoiceTexts) == 0 {
		return reply, nil, nil
	}
	if p.Title != nil && (strings.TrimSpace(*p.Title) == "" || len(*p.Title) > 500) {
		return reply, nil, nil
	}
	if p.Lines != nil {
		if len(*p.Lines) > 100 {
			return reply, nil, nil
		}
		for _, line := range *p.Lines {
			if len(line) > 4000 {
				return reply, nil, nil
			}
		}
	}
	known := map[string]bool{}
	for _, choice := range context.Scene.Choices {
		known[choice.ID] = true
	}
	seen := map[string]bool{}
	for _, choice := range p.ChoiceTexts {
		if !known[choice.ID] || seen[choice.ID] || strings.TrimSpace(choice.Text) == "" || len(choice.Text) > 500 {
			return reply, nil, nil
		}
		seen[choice.ID] = true
	}
	p.BaseRevisionID = job.InputRevisionID
	return reply, p, nil
}

// hasMultipleEndings requires generated interactive stories to offer distinct reachable endings.
func hasMultipleEndings(story json.RawMessage) bool {
	var nodes map[string]struct {
		Ending json.RawMessage `json:"ending"`
	}
	if json.Unmarshal(story, &nodes) != nil {
		return false
	}
	count := 0
	for _, node := range nodes {
		value := strings.TrimSpace(string(node.Ending))
		if value != "" && value != "null" && value != "false" && value != `""` {
			count++
		}
	}
	return count >= 2
}
