package pipeline

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	d "server-greate/internal/domain/runtime"
)

type mediaScope struct {
	Scope  string `json:"scope"`
	NodeID string `json:"nodeId"`
}

// scopedMediaRequest reads the server-resolved selection attached to a creative request.
func scopedMediaRequest(input d.SendInput) mediaScope {
	var scope mediaScope
	_ = json.Unmarshal(input.Context, &scope)
	return scope
}

// mediaScopeInstruction tells a role exactly which nodes its deliverable must cover.
func mediaScopeInstruction(role string, scope mediaScope, story map[string]json.RawMessage) string {
	if role != "storyboarding" && role != "video-production" || scope.Scope == "" {
		return ""
	}
	if scope.Scope == "node" {
		return fmt.Sprintf(" 本次只处理节点 %q，不得输出其他节点；该节点分镜包含 2 到 12 个有叙事作用的镜头。", scope.NodeID)
	}
	ids := make([]string, 0, len(story))
	for id := range story {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return " 本次覆盖当前作品的全部节点（含结局），节点 ID 必须恰好是：" + strings.Join(ids, "、") + "。每个节点分镜包含 2 到 12 个有叙事作用的镜头；不要只交一张概念图。"
}

// validateMediaScope rejects partial, cross-node or single-frame media deliverables.
func validateMediaScope(answer, role string, scope mediaScope, story map[string]json.RawMessage) error {
	if scope.Scope == "" || role != "storyboarding" && role != "video-production" {
		return nil
	}
	var artifact struct {
		NodeBoards map[string]struct {
			Shots []struct {
				ShotID string `json:"shotId"`
			} `json:"shots"`
		} `json:"nodeBoards"`
		VideoPlans []videoPlan `json:"videoPlans"`
	}
	if err := json.Unmarshal([]byte(answer), &artifact); err != nil {
		return err
	}
	expected := map[string]bool{}
	if scope.Scope == "node" {
		if _, exists := story[scope.NodeID]; !exists {
			return fmt.Errorf("selected node %s is absent from the input revision", scope.NodeID)
		}
		expected[scope.NodeID] = true
	} else {
		for id := range story {
			expected[id] = true
		}
	}
	actual := map[string]bool{}
	if role == "storyboarding" {
		for id, board := range artifact.NodeBoards {
			if len(board.Shots) < 2 || len(board.Shots) > 12 {
				return fmt.Errorf("nodeBoards[%s] needs 2 to 12 shots, at least two shots", id)
			}
			seen := map[string]bool{}
			for _, shot := range board.Shots {
				if shot.ShotID == "" || seen[shot.ShotID] {
					return fmt.Errorf("nodeBoards[%s] needs unique shot IDs", id)
				}
				seen[shot.ShotID] = true
			}
			actual[id] = true
		}
	} else {
		for _, plan := range artifact.VideoPlans {
			if plan.NodeID == "" || actual[plan.NodeID] {
				return fmt.Errorf("videoPlans needs one plan per distinct node")
			}
			if len(plan.ImageJobIDs) < 2 {
				return fmt.Errorf("videoPlans[%s] needs at least two source images", plan.NodeID)
			}
			actual[plan.NodeID] = true
		}
	}
	for id := range actual {
		if !expected[id] {
			return fmt.Errorf("node %s is outside the selected scope", id)
		}
	}
	for id := range expected {
		if !actual[id] {
			return fmt.Errorf("node %s is missing from the requested scope", id)
		}
	}
	return nil
}
