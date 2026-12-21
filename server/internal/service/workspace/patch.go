package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	d "server-greate/internal/domain/workspace"
)

type PatchInput struct {
	BaseRevisionID string                     `json:"baseRevisionId"`
	UpsertNodes    map[string]json.RawMessage `json:"upsertNodes,omitempty"`
	DeleteNodeIDs  []string                   `json:"deleteNodeIds,omitempty"`
	Title          *string                    `json:"title,omitempty"`
	Theme          *string                    `json:"theme,omitempty"`
}

// Patch applies explicit node replacements to an immutable base and persists through the ordinary conflict-safe change use case.
func (s *Service) Patch(ctx context.Context, owner, pid, key string, input PatchInput) (d.Project, error) {
	if input.BaseRevisionID == "" || strings.TrimSpace(key) == "" || len(key) > 128 {
		return d.Project{}, d.Fail("invalid_input", "局部修改需要基础版本和有效幂等键")
	}
	if len(input.UpsertNodes)+len(input.DeleteNodeIDs) == 0 && input.Title == nil && input.Theme == nil {
		return d.Project{}, d.Fail("invalid_input", "局部修改不能为空")
	}
	base, err := s.Revision(ctx, owner, pid, input.BaseRevisionID)
	if err != nil {
		return d.Project{}, err
	}
	story, err := patchStory(base.Story, input.UpsertNodes, input.DeleteNodeIDs)
	if err != nil {
		return d.Project{}, err
	}
	return s.Change(ctx, owner, pid, key, ChangeInput{BaseRevisionID: input.BaseRevisionID, Story: story, Title: input.Title, Theme: input.Theme})
}

// patchStory preserves untouched nodes and rejects deletions that would leave existing incoming links dangling.
func patchStory(raw json.RawMessage, upserts map[string]json.RawMessage, deleted []string) (json.RawMessage, error) {
	var nodes map[string]json.RawMessage
	if json.Unmarshal(raw, &nodes) != nil || nodes == nil {
		return nil, d.Fail("invalid_story", "剧情数据无效")
	}
	if len(upserts)+len(deleted) > d.MaxStoryNodes {
		return nil, d.Fail("invalid_input", fmt.Sprintf("一次最多修改 %d 个节点", d.MaxStoryNodes))
	}
	removed := map[string]bool{}
	for _, id := range deleted {
		if id == "" || removed[id] || nodes[id] == nil || upserts[id] != nil {
			return nil, d.Fail("invalid_input", "待删除节点无效、重复或同时被替换")
		}
		removed[id] = true
		delete(nodes, id)
	}
	for id, node := range upserts {
		if strings.TrimSpace(id) == "" {
			return nil, d.Fail("invalid_input", "节点 ID 不能为空")
		}
		nodes[id] = node
	}
	for _, rawNode := range nodes {
		var node struct {
			AutoNext string `json:"autoNext"`
			Choices  []struct {
				Next     string `json:"next"`
				TargetID string `json:"targetId"`
			} `json:"choices"`
		}
		if json.Unmarshal(rawNode, &node) != nil {
			return nil, d.Fail("invalid_story", "节点必须是有效对象")
		}
		if removed[node.AutoNext] {
			return nil, d.Fail("invalid_story", "请在同一次修改中更新指向已删除节点的跳转")
		}
		for _, choice := range node.Choices {
			target := choice.Next
			if target == "" {
				target = choice.TargetID
			}
			if removed[target] {
				return nil, d.Fail("invalid_story", "请在同一次修改中更新指向已删除节点的选项")
			}
		}
	}
	return json.Marshal(nodes)
}
