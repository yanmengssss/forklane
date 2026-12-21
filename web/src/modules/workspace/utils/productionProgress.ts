import type { CreativeDeliverable } from "../types/creative";
import type { Project } from "../types/project";
import type { NodeMedia } from "./projectMedia";

export type StageState = "done" | "active" | "pending";

export type ProductionStage = {
  id: "story" | "art" | "shots" | "video";
  label: string;
  detail: string;
  state: StageState;
};

export type ProductionSummary = {
  percent: number;
  canPlay: boolean;
  stages: ProductionStage[];
  missingShotNodeIds: string[];
  readyToRenderNodeIds: string[];
  nextHint: string;
  nextAiPrompt: string;
};

// SummarizeProduction computes overall pipeline completion and generates a contextual AI prompt.
export function summarizeProduction(
  project: Project,
  deliverables: CreativeDeliverable[],
  mediaByNode: Record<string, NodeMedia>,
  selectedNodeId?: string | null,
): ProductionSummary {
  const nodeIds = Object.keys(project.story);
  const totalNodes = nodeIds.length;
  const saved = Boolean(project.revisionId);
  const artDoc = deliverables.find((item) => item.kind === "art-direction");
  const boardDoc = deliverables.find((item) => item.kind === "storyboarding");

  const nodesWithShots = nodeIds.filter((id) =>
    (mediaByNode[id]?.shots.filter((shot) => !shot.simulated && !shot.outdated).length || 0) >= 2,
  );
  const readyShots = new Set(nodesWithShots);
  const missingShotNodeIds = nodeIds.filter((id) => !readyShots.has(id));
  const nodesWithFreshVideo = nodeIds.filter(
    (id) => Boolean(mediaByNode[id]?.videoUrl) && !mediaByNode[id]?.videoOutdated,
  );
  const readyToRenderNodeIds = nodesWithShots.filter(
    (id) => !mediaByNode[id]?.videoUrl || mediaByNode[id]?.videoOutdated,
  );

  const storyDone = saved && totalNodes > 0;
  const artDone = Boolean(artDoc && !artDoc.outdated);
  const shotsDone = totalNodes > 0 && nodesWithShots.length === totalNodes;
  const videoDone = totalNodes > 0 && nodesWithFreshVideo.length === totalNodes;

  const shotRatio = totalNodes > 0 ? nodesWithShots.length / totalNodes : 0;
  const videoRatio = totalNodes > 0 ? nodesWithFreshVideo.length / totalNodes : 0;
  const percent = Math.round(
    (storyDone ? 20 : 0) + (artDone ? 20 : artDoc ? 10 : 0) + shotRatio * 35 + videoRatio * 25,
  );

  const stages: ProductionStage[] = [
    {
      id: "story",
      label: "剧情图",
      detail: storyDone ? `${totalNodes} 节点` : "待保存",
      state: storyDone ? "done" : "active",
    },
    {
      id: "art",
      label: "美术设定",
      detail: artDone ? "已锁定" : artDoc ? "待续期" : "未创建",
      state: artDone ? "done" : storyDone ? "active" : "pending",
    },
    {
      id: "shots",
      label: "分镜图",
      detail: `${nodesWithShots.length}/${totalNodes}`,
      state: shotsDone ? "done" : artDoc ? "active" : "pending",
    },
    {
      id: "video",
      label: "节点视频",
      detail: `${nodesWithFreshVideo.length}/${totalNodes}`,
      state: videoDone ? "done" : nodesWithShots.length > 0 ? "active" : "pending",
    },
  ];

  const { nextHint, nextAiPrompt } = buildNextStep({
    project,
    artDoc,
    boardDoc,
    missingShotNodeIds,
    readyToRenderNodeIds,
    nodesWithShotsCount: nodesWithShots.length,
    selectedNodeId,
  });

  return { percent, canPlay: saved && videoDone, stages, missingShotNodeIds, readyToRenderNodeIds, nextHint, nextAiPrompt };
}

// BuildNextStep recommends one action for the current production stage.
function buildNextStep({
  project,
  artDoc,
  boardDoc,
  missingShotNodeIds,
  readyToRenderNodeIds,
  nodesWithShotsCount,
  selectedNodeId,
}: {
  project: Project;
  artDoc?: CreativeDeliverable;
  boardDoc?: CreativeDeliverable;
  missingShotNodeIds: string[];
  readyToRenderNodeIds: string[];
  nodesWithShotsCount: number;
  selectedNodeId?: string | null;
}) {
  const ref = `作品 ${project.id}（${project.title}，当前版本 ${project.revisionId || "未保存"}）`;
  if (!project.revisionId) {
    return {
      nextHint: "先保存作品，再通过 MCP 继续创作",
      nextAiPrompt: `请通过 Forklane MCP 读取${ref}并协助梳理剧情结构。`,
    };
  }
  if (!artDoc) {
    return {
      nextHint: "下一步：让 AI 客户端 锁定画风与角色/场景主参考图",
      nextAiPrompt: `请通过 Forklane MCP 读取${ref}与 get_creative_rules，先保存 art-direction（含英文 styleGuide.styleAnchor 与角色 identityAnchor），再调用 queue_deliverable_images 批量生成灰底三视图角色与空镜场景参考图。`,
    };
  }
  if (artDoc.outdated) {
    return {
      nextHint: "剧情已更新：可让 AI 客户端 一键续期美术设定",
      nextAiPrompt: `请通过 Forklane MCP 为${ref}调用 carry_forward_deliverable 将美术设定 ${artDoc.id} 续期到当前版本，然后继续推进分镜生图。`,
    };
  }
  if (nodesWithShotsCount === 0) {
    const pilot = selectedNodeId || (project.story.start ? "start" : missingShotNodeIds[0] || "start");
    const boardHint = boardDoc && !boardDoc.outdated
      ? `直接调用 queue_deliverable_images（deliverableId="${boardDoc.id}", nodeId="${pilot}"）`
      : `保存 storyboarding 后调用 queue_deliverable_images（nodeId="${pilot}"）`;
    return {
      nextHint: `建议先做样板间：仅生成节点 ${pilot} 的分镜图验收`,
      nextAiPrompt: `请通过 Forklane MCP 读取${ref}，先做样板间试产：${boardHint} 仅生成节点 ${pilot} 的分镜图，并用 get_batch_status 检查完成后让我验收画风与人物一致性。`,
    };
  }
  if (missingShotNodeIds.length > 0) {
    const sample = missingShotNodeIds.slice(0, 4).join("、");
    const suffix = missingShotNodeIds.length > 4 ? ` 等 ${missingShotNodeIds.length} 个节点` : "";
    return {
      nextHint: `还缺 ${missingShotNodeIds.length} 个节点的分镜图（${sample}${suffix}）`,
      nextAiPrompt: `请通过 Forklane MCP 读取${ref}，先用 get_production_status 核对进度并审查样片。仅为缺少有效分镜的节点（${missingShotNodeIds.join(", ")}）补齐镜头。用 get_batch_status 确认在途任务，避免重复提交。`,
    };
  }
  if (readyToRenderNodeIds.length > 0) {
    return {
      nextHint: `${readyToRenderNodeIds.length} 个节点已就绪，可点开节点直接「一键合成视频」`,
      nextAiPrompt: `请通过 Forklane MCP 读取${ref}，为以下已完成分镜图的节点调用 render_node_video 合成视频：${readyToRenderNodeIds.join(", ")}。`,
    };
  }
  return {
    nextHint: "全部节点视频已就绪，可点击顶部试玩或导出 HTML",
    nextAiPrompt: `请通过 Forklane MCP 检查${ref}，调用 validate_project 和 get_production_status，打开 playUrl 核对画面、声音、选择和结局。验收后用 export_html 导出。`,
  };
}
