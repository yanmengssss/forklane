package mcptransport

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	d "server-greate/internal/domain/workspace"
)

const serverInstructions = `Before drafting or revising, load and follow the relevant Forklane Skill. For an existing project use get_project_context(projectId, creativeKind) and read creativeRules; otherwise use get_creative_rules(kind). Switch Skills when changing stages. For discussion use creative-partner. Read project context before edits and use its revisionId. Pass the matching rulesVersion on creative writes. On creative_rules_required read the returned instructions, review and correct the draft before retrying. Save deliverables before generating assets or shots. Poll get_job until success before claiming media is ready.`

var ruleKinds = []string{"story-planning", "screenplay", "art-direction", "storyboarding", "asset-generation", "video-production", "creative-partner", "theme-life-simulation"}

// creativeRules identifies the exact instructions delivered to a stateless MCP client.
func (deps Dependencies) creativeRules(ctx context.Context, kind string) (map[string]any, error) {
	if !slices.Contains(ruleKinds, kind) {
		return nil, d.Fail("invalid_input", "unsupported creative rule")
	}
	instructions, err := deps.creativeInstructions(ctx, kind)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(instructions))
	return map[string]any{"kind": kind, "instructions": instructions, "rulesVersion": fmt.Sprintf("%s-%x", kind, digest[:8])}, nil
}

// attachRules adds only the requested Skill and the applicable project's narrative style.
func (deps Dependencies) attachRules(ctx context.Context, out map[string]any, kind, style string) error {
	rules, err := deps.creativeRules(ctx, kind)
	if err != nil {
		return err
	}
	out["creativeRules"] = rules
	if style == d.StyleLifeSimulation && kind != "theme-life-simulation" && kind != "video-production" && kind != "asset-generation" {
		theme, err := deps.creativeInstructions(ctx, "theme-life-simulation")
		if err != nil {
			return err
		}
		out["themeInstructions"] = strings.TrimPrefix(theme, mcpCreationContract)
	}
	return nil
}

type rulesRequired struct{ rules map[string]any }

// Error gives the client a recovery instruction without duplicating the Skill body.
func (e *rulesRequired) Error() string {
	return fmt.Sprintf("未执行本次操作。请先阅读 %s 规则，按要求复核并修订内容，再在工具参数顶层传入对应的 rulesVersion。", e.rules["kind"])
}

// requireRules stops a creative tool before any mutation when its stage or instruction version differs.
func (deps Dependencies) requireRules(ctx context.Context, kind, version string) error {
	rules, err := deps.creativeRules(ctx, kind)
	if err != nil {
		return err
	}
	if version != rules["rulesVersion"] {
		return &rulesRequired{rules: rules}
	}
	return nil
}

const mcpCreationContract = `Forklane MCP 创作提交契约

你在 AI 客户端 中负责创作和编排；服务端不会再用聊天模型替你理解、改写或自动提交这些成果。下面是 MCP 的实际执行方式，旧 Worker 的自动生成描述不适用于此连接。

动笔前读取当前阶段规则，切换阶段时用 get_creative_rules(kind) 或 get_project_context(creativeKind) 获取对应规则。写入工具的顶层参数 rulesVersion 使用本阶段返回值。剧情图用 screenplay，资料用对应 kind，资产生图用 asset-generation，分镜生图用 storyboarding，视频用 video-production。讨论时用 creative-partner。作品风格为 life_sim 时结合 theme-life-simulation 配方。

1. 先调用 get_project_context 获取当前 revisionId、节点和资料摘要；用 get_deliverable 按需读取策划、剧本、美术和分镜内容。保持用户指定范围，保留无关节点、稳定 ID 和已有设定。
2. 剧情是以节点 ID 为键的对象，起点 start。节点支持 title、chapter、scene、text、lines（字符串数组）、shots（字符串数组）、choices、autoNext、ending。choices 使用稳定 id、text、next；数值条件 requires 和效果 effect 使用 money、skill、kin、energy（0–7）。详细镜头对象存入分镜资料，不写入 story.shots。
3. apply_story_changes 接受 baseRevisionId。小范围修改用 upsertNodes（每个受影响节点的完整对象）及 deleteNodeIds，未提及的节点保持不变；完整重写才用 story。必须在同一修改中处理指向删除节点的选项。提交后采用返回的新 revisionId；使用 validate_project 检查结构。结构校验通过不等于叙事质量已验收。
4. save_deliverable 保存独立资料：kind 仅支持 story-planning、screenplay、art-direction、storyboarding，content 为相应结构化对象，baseRevisionId 为当前剧情版本。可附 sourceRevisionId、assumptions、issues。写完剧本并更新剧情后，使用新 revisionId 保存对应资料。保存资料只返回 deliverable.id，不会自动改剧情或提交媒体。若仅微调了剧情文案导致未受影响的资料标为 outdated，可用 carry_forward_deliverable 一键将旧资料续期到当前 revisionId，无需重吐整份 JSON。
5. 美术设定完成后，可用 queue_deliverable_images 按 art-direction 资料一键批量入队，或逐项调用 generate_image：inputRevisionId、sourceDeliverableId（art-direction 资料 ID）、assetId、assetKind（character/location/prop）、assetName、prompt。asset-generation 的产物也先归入 art-direction。不要填写 sourceJobId 或虚构内部聊天任务。
6. 分镜资料使用 nodeBoards[nodeId].shots，每个镜头含稳定 shotId、imagePrompt、subtitle、durationSeconds（1–10 秒）、referenceAssetIds。**首次全量出图优先采用“样板间（Pilot）门禁”**：先出核心角色三视图与主场景空镜并选用版本，再用 queue_deliverable_images 仅传 nodeId="start"（或 1 个代表节点）试产 2–3 张样板分镜，待检查确认画风、人物脸部与字幕节奏后，再不传 nodeId 批量铺开其余节点；也可逐镜调用 generate_image。同批镜头共用 batchId；新的整批重做用新 batchId。参考资产 ID 由 list_assets 获取，选用图片由服务端固定。
7. generate_image 与 queue_deliverable_images 返回排队任务；批量查询可用 get_batch_status（按 batchId 或 sourceDeliverableId 汇总进度），单任务用 get_job 查询成功后，get_media_image 可检查图片，select_asset_version 选用参考图。局部重绘可传 sourceMediaId，保留原 assetId 或 nodeId/shotId/batchId，不与 sourceDeliverableId 同传；分镜构图满意但人物/服装漂移时，可同时传 preserveComposition=true 与 referenceAssetIds，服务端会将原镜头固定为 Image 1 保留构图并按参考资产纠偏。
8. render_node_video 接收节点、当前 inputRevisionId、按顺序排列的 imageJobIds、secondsPerImage，以及对应 frames（imageJobId/shotId/subtitle/durationSeconds）。它合成静帧、字幕与旁白，不产生连续动作视频。video-production 无独立 save_deliverable 类型，明确计划后调用渲染工具。
9. 每次创建、修改、保存和生成操作使用稳定 idempotencyKey；相同键只能重试相同请求。版本冲突时重新读取并合并，不盲目覆盖。任务成功和文件可读前不要声称已完成。外部图片用 register_media 上传 PNG/JPEG 字节后登记，不能将本地路径或任意 URL 当作已保存素材。
10. 逐场核对视频时用 get_production_status 读取当前 revisionId、nodes、missingVideoNodeIds 和 reviewVideoNodeIds。对照 videoJobId 实际看片。分镜以每个节点最新同版 storyboarding 的 shots 顺序为准。外部 MP4 按 nodeId 用 register_media 登记，超过请求上限时用带凭据的 POST /api/v1/projects/{projectId}/media-imports 上传。
11. 可在完整 screenplay 内附 transcripts，键为节点 ID，值为 {videoJobId,lines}，仅对应成片会显示定剪对白。story-planning 可附 afterword，含 title、intro、source 和 choices（选项 ID 到复盘文字），通关后按本轮选择展示。
12. 调用 validate_project 检查图结构。全片就绪后，在已认证的浏览器打开 get_production_status 返回的 production.playUrl，验证声音、画面、条件、选择和结局。export_html 固化单文件播放器，export_project 保留可编辑工程。文件下载需要当前连接凭据或浏览器登录。

以下为创作内容要求：
`

// creativeInstructions reuses role guidance while replacing legacy chat execution assumptions with the actual MCP contract.
func (deps Dependencies) creativeInstructions(ctx context.Context, kind string) (string, error) {
	rule, err := deps.Skills.Role(ctx, kind)
	if err != nil {
		return "", err
	}
	content := strings.ReplaceAll(rule, "\r\n", "\n")
	if kind == "storyboarding" {
		review, err := deps.Skills.StoryboardReview()
		if err != nil {
			return "", err
		}
		content = strings.ReplaceAll(content, "[复验记录](review.md)", "复验记录（附在下方）")
		content += "\n\n" + strings.ReplaceAll(review, "\r\n", "\n")
	}
	content = strings.ReplaceAll(content, "先读 [交接契约](../contract.md)。", "遵守上述 MCP 创作提交契约。")
	content = strings.ReplaceAll(content, "聊天 Worker 的", "MCP 的")
	content = strings.ReplaceAll(content, "系统会在本次结构化交付校验通过后，自动把 `imagePrompts` 提交到异步生图队列；你无需调用媒体接口，也不要在回复中声称无法提交生图任务。", "调用 save_deliverable 保存 art-direction，随后使用返回的资料 ID 逐项调用 generate_image 提交异步生图。")
	content = strings.ReplaceAll(content, "设定经校验后提交生图队列；", "设定保存后由 AI 客户端 显式调用 generate_image；")
	content = strings.ReplaceAll(content, "通过交付校验后，系统会将每项提示词与资产身份一起持久写入图片任务并提交生图。", "将提示词和资产身份保存为 art-direction 资料，再显式调用 generate_image；保存资料本身不会开始生图。")
	content = strings.ReplaceAll(content, "仅引用当前作品当前版本中已经完成的图片任务。", "仅引用 list_project_media 返回的当前作品有效且已完成图片；继承图片标为 outdated 时先核对是否仍适用。")
	content = strings.ReplaceAll(content, "系统从镜头图片任务中的 `shotId`、`subtitle`、`durationSeconds` 生成逐镜计划。", "从镜头图片任务读取 `shotId`、`subtitle`、`durationSeconds`，将逐镜计划作为 render_node_video 的 frames 显式提交。")
	return mcpCreationContract + content, nil
}
