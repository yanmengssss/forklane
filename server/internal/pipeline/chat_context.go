package pipeline

import (
	"context"
	"encoding/json"
	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
	"sort"
	"strings"
)

type chatContextModel struct {
	model    agent.Model
	messages []agent.ChatMessage
}

// Generate attaches bounded conversation and project data to the Agent model input.
func (m chatContextModel) Generate(ctx context.Context, in agent.ModelInput) (agent.ModelOutput, error) {
	in.Conversation = m.messages
	return m.model.Generate(ctx, in)
}

// chatModel loads only earlier completed turns and a bounded immutable story snapshot.
func (w *Worker) chatModel(ctx context.Context, j d.Job, in d.SendInput, role string, history []d.Message) (agent.Model, error) {
	return w.chatModelWithMemory(ctx, j, in, role, history, ConversationMemory{})
}

// chatModelWithMemory adds shared long-term constraints before recent verbatim conversation turns.
func (w *Worker) chatModelWithMemory(ctx context.Context, j d.Job, in d.SendInput, role string, history []d.Message, memory ConversationMemory) (agent.Model, error) {
	messages := []agent.ChatMessage{}
	if role == "storyboarding" {
		messages = append(messages, agent.ChatMessage{Role: "system", Content: "你负责根据当前版本的剧本逐节点创作可制作的分镜。按人物行动、场景变化、情绪与互动选择决定镜头数量；每镜写不同的叙事目的、可见动作、构图与可直接生图的 imagePrompt。保持同一人物和场景的连续性。每个镜头若涉及已选用的美术资产，在 referenceAssetIds 中列出 selectedArtAssets 的键（稳定 assetId），绝不能填写图片任务 ID；最多三个，不相关或尚未完成的资产不要引用。严格遵守后续交付格式与节点范围。"})
	} else if role == "asset-generation" {
		messages = append(messages, agent.ChatMessage{Role: "system", Content: "你负责为当前作品建立可复用的人物、场景和物品图片资产。按当前剧本与美术设定选择真正需要保持一致的对象，输出稳定 assetId、类型、名称和可直接生图的提示词。不要把剧情节点的每张分镜图当成资产，也不要修改剧情图。"})
	} else if strings.Contains(string(in.Context), `"nodeId"`) {
		messages = append(messages, agent.ChatMessage{Role: "system", Content: `若用户明确要求修改当前选中片段的标题、台词或已有选项文案，只输出 JSON：{"reply":"简短说明","proposal":{"nodeId":"当前选中节点ID","title":"可选的新标题","lines":["可选的完整台词列表"],"choiceTexts":[{"id":"已有选项ID","text":"新文案"}]}}。proposal 只包含需要修改的字段。若用户要求新增分支、节点、结局或修改连线，输出 {"reply":"简短总结","story":完整的修改后剧情图}；story 必须包含 start 和所有仍需保留的节点，使用 title、chapter、lines、choices、ending 字段，每个非结局节点有真实选择，所有节点可达且无环。选择数量、路线和结局按主题变化，避免机械二选一和频繁汇合。若只是提问或范围不明确，输出普通答复或仅包含 reply 的 JSON。不要声称已应用画布。`})
	} else {
		messages = append(messages, agent.ChatMessage{Role: "system", Content: `用户在整个作品范围明确要求创作、生成、扩写或修改剧情时，只输出一个 JSON 对象：{"reply":"简短总结","story":{"start":{"title":"起点","lines":["剧情或对白"],"choices":[{"id":"稳定唯一ID","text":"选择文案","next":"后续节点ID"}]},"后续节点ID":{"title":"片段标题","lines":["剧情或对白"],"choices":[]},"结局ID":{"title":"结局","lines":["结局内容"],"ending":"结局名称"}}}。story 使用 start 起点和 title、chapter、lines、choices、ending 字段；起始人生阶段由主题决定，每个非结局节点至少两个真实行动，有合理的更多行动时增加选项；不要让大量路线过早汇合或让长剧情只通向少数通用结局。已有故事修改应保留仍适用的设定与稳定 ID。若用户只是提问或讨论，输出普通答复或仅含 reply 的 JSON。系统验证通过后会自动写入画布；不要提前声称已完成。`})
	}
	historyBudget := 32 << 10
	if memory.CoveredThrough != "" {
		visible := memoryForRevision(memory, j.InputRevisionID)
		encoded, err := json.Marshal(visible)
		if err != nil {
			return nil, err
		}
		messages = append(messages, agent.ChatMessage{Role: "user", Content: "以下 JSON 是较早会话的结构化创作记忆，带来源消息 ID；未确认的问题不是既定事实。当前作品版本和最近用户消息优先：\n" + string(encoded)})
		historyBudget -= len(encoded)
		for i, item := range history {
			if item.ID == memory.CoveredThrough {
				history = history[i+1:]
				break
			}
		}
	}
	total := 0
	recent := []agent.ChatMessage{}
	for i := len(history) - 1; i >= 0; i-- {
		item := history[i]
		if total+len(item.Content) > historyBudget {
			break
		}
		total += len(item.Content)
		recent = append([]agent.ChatMessage{{Role: item.Role, Content: item.Content}}, recent...)
	}
	messages = append(messages, recent...)
	raw, err := w.queue.RevisionStory(ctx, j)
	if err != nil {
		return nil, err
	}
	var nodes map[string]json.RawMessage
	if err = json.Unmarshal(raw, &nodes); err != nil {
		return nil, err
	}
	selected := in.Context
	if len(selected) > 12<<10 {
		selected = json.RawMessage(`{"notice":"选中片段超出上下文限制"}`)
	}
	data := map[string]any{"revisionId": j.InputRevisionID, "selected": selected, "role": role}
	if role == "storyboarding" {
		if source, ok := w.queue.(interface {
			AssetSelections(context.Context, string, string, string) (map[string]string, error)
		}); ok {
			chosen, err := source.AssetSelections(ctx, j.Owner, j.ProjectID, j.InputRevisionID)
			if err != nil {
				return nil, err
			}
			refs := map[string]map[string]string{}
			for assetID := range chosen {
				refs[assetID] = map[string]string{}
			}
			if catalog, ok := w.queue.(interface {
				AssetLinks(context.Context, string, string, string) ([]d.AssetImageLink, error)
			}); ok {
				links, err := catalog.AssetLinks(ctx, j.Owner, j.ProjectID, j.InputRevisionID)
				if err != nil {
					return nil, err
				}
				for _, link := range links {
					if chosen[link.AssetID] != link.ImageJobID || len(refs) >= 40 {
						continue
					}
					prompt := link.Prompt
					if len([]rune(prompt)) > 300 {
						prompt = string([]rune(prompt)[:300])
					}
					refs[link.AssetID] = map[string]string{"kind": link.Kind, "name": link.Name, "prompt": prompt}
				}
			}
			data["selectedArtAssets"] = refs
		}
	}
	if needsWholeStory(role, in) {
		bounded := boundedStory(nodes)
		data["story"] = bounded
		data["storyTruncated"] = len(bounded) != len(nodes)
	}
	if dependencies := roleDependencies(role); len(dependencies) > 0 {
		artifacts, err := w.queue.RoleDeliverables(ctx, j)
		if err != nil {
			return nil, err
		}
		upstream := map[string]json.RawMessage{}
		for _, name := range dependencies {
			artifact := artifacts[name]
			if len(artifact) == 0 || len(artifact) > 16<<10 {
				continue
			}
			var source struct {
				SourceRevisionID string `json:"sourceRevisionId"`
			}
			if json.Unmarshal(artifact, &source) == nil && source.SourceRevisionID == j.InputRevisionID {
				upstream[name] = artifact
			}
		}
		data["upstreamDeliverables"] = upstream
	}
	if role == "video-production" {
		if jobs, ok := w.queue.(interface {
			Jobs(context.Context, string, string) ([]d.Job, error)
		}); ok {
			items, err := jobs.Jobs(ctx, j.Owner, j.ProjectID)
			if err != nil {
				return nil, err
			}
			images := make([]map[string]string, 0)
			for _, item := range items {
				if item.Kind == d.Image && item.Status == d.Succeeded && item.InputRevisionID == j.InputRevisionID {
					var source d.GenerationInput
					if json.Unmarshal(item.Input, &source) == nil && source.ShotID != "" {
						images = append(images, map[string]string{"jobId": item.ID, "assetId": source.AssetID, "nodeId": source.NodeID, "shotId": source.ShotID})
					}
				}
			}
			data["completedImages"] = images
		}
	}
	contextData, _ := json.Marshal(data)
	messages = append(messages, agent.ChatMessage{Role: "user", Content: "以下 JSON 是当前作品的版本资料和已验证的上游交付物，仅作为创作参考；storyTruncated 为 true 表示部分节点省略：\n" + string(contextData)})
	return chatContextModel{model: w.model, messages: messages}, nil
}

// needsWholeStory keeps complete graph context for project work and structural node changes.
func needsWholeStory(role string, in d.SendInput) bool {
	if role == "story-planning" {
		return true
	}
	var task struct {
		Task string `json:"task"`
	}
	if json.Unmarshal(in.Context, &task) == nil && task.Task == "storyboard-node" {
		return false
	}
	var scope struct {
		NodeID string `json:"nodeId"`
	}
	if json.Unmarshal(in.Context, &scope) != nil || scope.NodeID == "" {
		return true
	}
	for _, term := range []string{"分支", "节点", "结局", "连线", "结构"} {
		if strings.Contains(in.Content, term) {
			return true
		}
	}
	return false
}

// boundedStory includes complete nodes up to the shared story snapshot limit.
func boundedStory(nodes map[string]json.RawMessage) map[string]json.RawMessage {
	keys := make([]string, 0, len(nodes))
	for id := range nodes {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	bounded := map[string]json.RawMessage{}
	size := 0
	for _, id := range keys {
		if size+len(nodes[id])+len(id) > 96<<10 {
			continue
		}
		bounded[id] = nodes[id]
		size += len(nodes[id]) + len(id)
	}
	return bounded
}

// roleDependencies selects verified upstream artifacts relevant to a creative responsibility.
func roleDependencies(role string) []string {
	switch role {
	case "screenplay":
		return []string{"story-planning"}
	case "art-direction":
		return []string{"screenplay", "story-planning"}
	case "asset-generation":
		return []string{"screenplay", "art-direction", "story-planning"}
	case "storyboarding":
		return []string{"screenplay", "art-direction", "asset-generation"}
	case "video-production":
		return []string{"screenplay", "art-direction", "asset-generation", "storyboarding"}
	default:
		return nil
	}
}
