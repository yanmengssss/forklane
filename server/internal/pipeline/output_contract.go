package pipeline

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
	"server-greate/internal/domain/workspace"
)

// chatOutputContract selects the required artifact format for an explicit creation request.
func chatOutputContract(role string, input d.SendInput, job d.Job) (agent.OutputContract, string) {
	var requested struct {
		Task string `json:"task"`
	}
	_ = json.Unmarshal(input.Context, &requested)
	creativeTask := requested.Task == "storyboard" || requested.Task == "storyboard-node" || requested.Task == "video" || requested.Task == "assets"
	if !creativeTask && storyRequested(input) {
		minimum := minimumDecisionNodes(input.Content)
		instruction := "只输出含 reply 和完整 story 的 JSON 对象；系统会校验剧情图并自动写入画布。先按主题设计不同的人生路线，再写节点：每个非结局节点至少两个有不同结果的行动；在有三种以上真实行动的局面使用更多选项，不要机械地全部二选一。让选择持续影响后续经历，避免大量分支很快汇回同一场景；结局数量随选择节点和实际不同的归宿增加，不要让长剧情只落入少数通用结局。不要预设年龄、职业、地点或固定情节。"
		return agent.OutputContract{Name: "story", Validate: func(answer string) error {
			_, _, story := parseChatResult(answer, job, input)
			if story == nil {
				return errors.New("reply and a complete, valid story graph with two endings are required")
			}
			return validateInteractiveStory(story, minimum)
		}}, instruction
	}
	if !creativeTask && sceneTextRequested(input) {
		return agent.OutputContract{Name: "scene-proposal", Validate: func(answer string) error {
			_, proposal, _ := parseChatResult(answer, job, input)
			if proposal == nil {
				return errors.New("reply and a proposal for the selected node are required")
			}
			return nil
		}}, "只输出含 reply 和 proposal 的 JSON 对象，proposal 只能修改选中片段的标题、完整台词或已有选项文案。"
	}
	if !deliverableRequested(input.Content) {
		return agent.OutputContract{}, ""
	}
	fields := map[string][]string{
		"story-planning":   {"storyBible", "characters", "beats", "branchPlan", "endingGoals"},
		"screenplay":       {"storyDraft", "continuityNotes"},
		"art-direction":    {"styleGuide", "characterSheets", "locationSheets", "propSheets", "referencePlan", "imagePrompts"},
		"asset-generation": {"assetPrompts"},
		"storyboarding":    {"nodeBoards"},
		"video-production": {"videoPlans"},
	}[role]
	if len(fields) == 0 {
		return agent.OutputContract{}, ""
	}
	instruction := "只输出 JSON 对象，包含 reply、sourceRevisionId、assumptions、issues 和以下交付字段：" + strings.Join(fields, "、") + "。字段内容须具体且非空。"
	if role == "art-direction" {
		instruction += " imagePrompts 为需要提交生图的数组，每项包含稳定 assetId 和可直接用于生图的 prompt。"
	}
	if role == "asset-generation" {
		instruction += " assetPrompts 为可复用人物、场景或物品资产的数组；每项包含稳定 assetId、kind（character/location/prop）、name 和 1–4000 字的 prompt。不要把普通分镜图列为资产。"
	}
	if role == "storyboarding" {
		instruction += " nodeBoards 以节点 ID 为键，每个节点的 shots 数组含 2 到 12 个镜头；每个镜头必须有非空 shotId、purpose、visualAction、framing、imagePrompt、subtitle 和 1 到 10 的 durationSeconds。subtitle 是该镜头实际显示的简短字幕，必须根据当前节点 lines 编写，镜头顺序与字幕顺序一致；durationSeconds 按字幕阅读和画面动作决定。imagePrompt 须可直接生图。若镜头涉及 selectedArtAssets 中已选用的人物、场景或物品，referenceAssetIds 只能填写 selectedArtAssets 的键即稳定 assetId，绝不能填写图片任务 ID，最多三个；没有合适资产时填空数组。assumptions 和 issues 必须为数组；若提供 audioCues、narrationIds、characterVersionIds，须为数组。"
	}
	if role == "video-production" {
		instruction += " videoPlans 为数组，每项包含稳定 assetId、nodeId、已完成图片任务的 imageJobIds，以及每张展示秒数 secondsPerImage。"
	}
	return agent.OutputContract{Name: role, Validate: func(answer string) error {
		return validateRoleDeliverable(answer, fields, job.InputRevisionID, role)
	}}, instruction
}

// sceneTextRequested identifies selected-node copy changes that can become proposals.
func sceneTextRequested(input d.SendInput) bool {
	var scope struct {
		NodeID string `json:"nodeId"`
	}
	if json.Unmarshal(input.Context, &scope) != nil || scope.NodeID == "" {
		return false
	}
	for _, term := range []string{"改", "修改", "重写", "润色", "调整"} {
		if strings.Contains(input.Content, term) {
			for _, field := range []string{"标题", "台词", "对白", "文案", "选项"} {
				if strings.Contains(input.Content, field) {
					return true
				}
			}
		}
	}
	return false
}

// deliverableRequested distinguishes a requested artifact from a question or discussion.
func deliverableRequested(content string) bool {
	for _, term := range []string{"生成", "输出", "写一份", "制作", "设计一份"} {
		if strings.Contains(content, term) {
			return true
		}
	}
	return false
}

// validateRoleDeliverable checks shared metadata and each role's required sections.
func validateRoleDeliverable(answer string, fields []string, revisionID, role string) error {
	var artifact map[string]json.RawMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(answer)), &artifact); err != nil || artifact == nil {
		return errors.New("answer must be a JSON object")
	}
	var reply, source string
	if json.Unmarshal(artifact["reply"], &reply) != nil || strings.TrimSpace(reply) == "" {
		return errors.New("reply must be a nonempty string")
	}
	if json.Unmarshal(artifact["sourceRevisionId"], &source) != nil || source != revisionID {
		return errors.New("sourceRevisionId must match the input revision")
	}
	for _, name := range []string{"assumptions", "issues"} {
		var items []json.RawMessage
		if json.Unmarshal(artifact[name], &items) != nil || items == nil {
			return fmt.Errorf("%s must be an array", name)
		}
	}
	for _, name := range fields {
		value := strings.TrimSpace(string(artifact[name]))
		allowEmptyArray := name == "characterSheets" || name == "locationSheets" || name == "propSheets" || name == "audioCues" || name == "assetReferences" || name == "continuityNotes"
		if value == "" || value == "null" || value == `""` || value == "{}" || value == "[]" && !allowEmptyArray {
			return fmt.Errorf("%s must contain a deliverable", name)
		}
		var decoded any
		if json.Unmarshal(artifact[name], &decoded) != nil {
			return fmt.Errorf("%s must be valid JSON", name)
		}
		switch name {
		case "storyBible", "storyDraft", "styleGuide", "referencePlan", "nodeBoards":
			if _, ok := decoded.(map[string]any); !ok {
				return fmt.Errorf("%s must be an object", name)
			}
		case "characters", "beats", "branchPlan", "endingGoals", "characterSheets", "locationSheets", "propSheets", "audioCues", "imagePrompts", "assetPrompts", "videoPlans":
			if _, ok := decoded.([]any); !ok {
				return fmt.Errorf("%s must be an array", name)
			}
		case "continuityNotes", "assetReferences":
			switch decoded.(type) {
			case []any, map[string]any:
			default:
				return fmt.Errorf("%s must be an array or object", name)
			}
		}
	}
	if role == "screenplay" {
		story, err := workspace.NormalizeStory(artifact["storyDraft"])
		if err != nil || !workspace.ValidateStory(story).Valid {
			return errors.New("storyDraft must be a valid playable graph")
		}
	}
	if role == "story-planning" {
		for _, section := range []string{"characters", "beats", "branchPlan", "endingGoals"} {
			if err := validateObjectArray(artifact[section], section, false); err != nil {
				return err
			}
		}
	}
	if role == "art-direction" {
		for _, section := range []string{"characterSheets", "locationSheets", "propSheets"} {
			if err := validateObjectArray(artifact[section], section, true); err != nil {
				return err
			}
		}
		var prompts []imagePrompt
		if json.Unmarshal(artifact["imagePrompts"], &prompts) != nil || len(prompts) == 0 {
			return errors.New("imagePrompts must contain image requests")
		}
		seen := map[string]bool{}
		for _, item := range prompts {
			if strings.TrimSpace(item.AssetID) == "" || strings.TrimSpace(item.Prompt) == "" || utf8.RuneCountInString(item.Prompt) > 4000 || seen[item.AssetID] {
				return errors.New("imagePrompts requires unique assetId and a 1-4000 character prompt")
			}
			seen[item.AssetID] = true
		}
	}
	if role == "asset-generation" {
		var prompts []imagePrompt
		if json.Unmarshal(artifact["assetPrompts"], &prompts) != nil || len(prompts) == 0 {
			return errors.New("assetPrompts must contain assets")
		}
		seen := map[string]bool{}
		for _, item := range prompts {
			if strings.TrimSpace(item.AssetID) == "" || strings.TrimSpace(item.Name) == "" || utf8.RuneCountInString(item.Name) > 120 || strings.TrimSpace(item.Prompt) == "" || utf8.RuneCountInString(item.Prompt) > 4000 || item.Kind != "character" && item.Kind != "location" && item.Kind != "prop" || seen[item.AssetID] {
				return errors.New("assetPrompts requires unique assetId, kind, name and prompt")
			}
			seen[item.AssetID] = true
		}
	}
	if role == "storyboarding" {
		var boards map[string]struct {
			Shots []map[string]json.RawMessage `json:"shots"`
		}
		if json.Unmarshal(artifact["nodeBoards"], &boards) != nil || len(boards) == 0 {
			return errors.New("nodeBoards must contain nodes with shots")
		}
		for nodeID, board := range boards {
			if len(board.Shots) == 0 {
				return fmt.Errorf("nodeBoards[%s] must contain shots", nodeID)
			}
			for _, shot := range board.Shots {
				for _, field := range []string{"shotId", "purpose", "visualAction", "framing", "imagePrompt", "subtitle"} {
					var value string
					if json.Unmarshal(shot[field], &value) != nil || strings.TrimSpace(value) == "" {
						return fmt.Errorf("nodeBoards[%s].shots requires %s", nodeID, field)
					}
				}
				var duration int
				if json.Unmarshal(shot["durationSeconds"], &duration) != nil || duration < 1 || duration > 10 {
					return fmt.Errorf("nodeBoards[%s].shots requires durationSeconds from 1 to 10", nodeID)
				}
				var subtitle string
				_ = json.Unmarshal(shot["subtitle"], &subtitle)
				if utf8.RuneCountInString(subtitle) > 200 {
					return fmt.Errorf("nodeBoards[%s].shots subtitle exceeds 200 characters", nodeID)
				}
				for _, field := range []string{"narrationIds", "characterVersionIds"} {
					if len(shot[field]) == 0 {
						continue
					}
					var values []string
					if json.Unmarshal(shot[field], &values) != nil || values == nil {
						return fmt.Errorf("nodeBoards[%s].shots requires %s array", nodeID, field)
					}
				}
				if raw := shot["referenceAssetIds"]; len(raw) > 0 {
					var ids []string
					if json.Unmarshal(raw, &ids) != nil || ids == nil || len(ids) > 3 {
						return fmt.Errorf("nodeBoards[%s].shots requires up to three referenceAssetIds", nodeID)
					}
					seen := map[string]bool{}
					for _, id := range ids {
						if strings.TrimSpace(id) == "" || seen[id] {
							return fmt.Errorf("nodeBoards[%s].shots has invalid referenceAssetIds", nodeID)
						}
						seen[id] = true
					}
				}
				var prompt string
				_ = json.Unmarshal(shot["imagePrompt"], &prompt)
				if utf8.RuneCountInString(prompt) > 4000 {
					return fmt.Errorf("nodeBoards[%s].shots imagePrompt exceeds 4000 characters", nodeID)
				}
			}
		}
	}
	if role == "video-production" {
		var plans []videoPlan
		if json.Unmarshal(artifact["videoPlans"], &plans) != nil || len(plans) == 0 {
			return errors.New("videoPlans must contain video requests")
		}
		for _, item := range plans {
			if strings.TrimSpace(item.AssetID) == "" || len(item.ImageJobIDs) == 0 || len(item.ImageJobIDs) > 12 || item.SecondsPerImage < 1 || item.SecondsPerImage > 10 {
				return errors.New("videoPlans requires assetId, imageJobIds and secondsPerImage")
			}
		}
	}
	return nil
}

// validateObjectArray rejects placeholder strings in sections containing structured records.
func validateObjectArray(raw json.RawMessage, section string, requireIdentity bool) error {
	var records []map[string]json.RawMessage
	if json.Unmarshal(raw, &records) != nil || records == nil {
		return fmt.Errorf("%s must contain objects", section)
	}
	for _, record := range records {
		if len(record) == 0 {
			return fmt.Errorf("%s contains an empty object", section)
		}
		if requireIdentity {
			var id string
			if json.Unmarshal(record["id"], &id) != nil || strings.TrimSpace(id) == "" || len(record["version"]) == 0 {
				return fmt.Errorf("%s entries need id and version", section)
			}
		}
	}
	return nil
}
