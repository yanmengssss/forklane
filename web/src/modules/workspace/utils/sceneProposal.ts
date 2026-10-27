import type { Project, Scene } from "../types/project";
import type { SceneProposal } from "../types/api";

// ApplySceneProposal previews a bounded patch without changing other scene data or graph targets.
export function applySceneProposal(
  project: Project,
  proposal: SceneProposal,
): Project {
  if (!project.revisionId || proposal.baseRevisionId !== project.revisionId)
    throw new Error("作品版本已变化，请重新对话生成建议");
  const scene = project.story[proposal.nodeId];
  if (!scene) throw new Error("目标片段已不存在");
  const patch: Partial<Scene> = {};
  if (proposal.title !== undefined) {
    if (
      typeof proposal.title !== "string" ||
      !proposal.title.trim() ||
      proposal.title.length > 500
    )
      throw new Error("标题建议无效");
    patch.title = proposal.title.trim();
  }
  if (proposal.lines !== undefined) {
    if (
      !Array.isArray(proposal.lines) ||
      proposal.lines.length > 100 ||
      proposal.lines.some(
        (line) => typeof line !== "string" || line.length > 4000,
      )
    )
      throw new Error("台词建议无效");
    patch.lines = proposal.lines;
  }
  if (proposal.choiceTexts?.length) {
    const choiceTexts = proposal.choiceTexts;
    const texts = new Map(
      choiceTexts.map((choice) => [choice.id, choice.text]),
    );
    if (
      texts.size !== choiceTexts.length ||
      choiceTexts.some(
        (choice) =>
          !scene.choices?.some((item) => item.id === choice.id) ||
          !choice.text?.trim() ||
          choice.text.length > 500,
      )
    )
      throw new Error("选项文案建议无效");
    patch.choices = scene.choices?.map((choice) => ({
      ...choice,
      text: (choice.id ? texts.get(choice.id) : undefined) || choice.text,
    }));
  }
  if (!Object.keys(patch).length) throw new Error("建议中没有可应用的修改");
  return {
    ...project,
    story: { ...project.story, [proposal.nodeId]: { ...scene, ...patch } },
  };
}
