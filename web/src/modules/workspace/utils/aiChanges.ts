import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { getProject } from "../api/projects";
import type { Project } from "../types/project";
import type { SceneProposal } from "../types/api";
import { stableJSON } from "./projectData";
import { projectContent } from "./projectSubmission";
import { applySceneProposal } from "./sceneProposal";

interface AiChangeContext {
  latest: () => Project;
  acknowledged: () => Project | null;
  acknowledge: (project: Project) => void;
  pending: () => boolean;
  save: () => Promise<boolean>;
  persist: (snapshot: Project, base: Project) => Promise<Project>;
  applied: (project: Project) => void;
  setBusy: (busy: boolean) => void;
  setRunning: (running: boolean) => void;
  setBlocked: (blocked: boolean) => void;
  reportSaveError: (error: unknown) => void;
}

// CreateAiChanges coordinates chat suggestions with the acknowledged project revision.
export function createAiChanges(context: AiChangeContext) {
  // ApplyProposal saves pending edits before applying a versioned scene suggestion.
  async function applyProposal(proposal: SceneProposal) {
    if (!(await context.save())) return false;
    const base = context.acknowledged();
    if (!base || base.id !== context.latest().id) return false;
    if (
      stableJSON(projectContent(context.latest())) !==
      stableJSON(projectContent(base))
    ) {
      message.warning("画布仍有未保存的编辑，请保存后重试");
      return false;
    }
    try {
      const next = applySceneProposal(base, proposal);
      if (
        stableJSON(projectContent(next)) === stableJSON(projectContent(base))
      ) {
        message.info("建议内容与当前片段相同");
        return false;
      }
      context.setRunning(true);
      context.setBusy(true);
      const confirmed = await context.persist(next, base);
      context.applied(confirmed);
      message.success("建议已应用到画布，可撤销");
      return true;
    } catch (error) {
      context.reportSaveError(error);
      return false;
    } finally {
      context.setRunning(false);
      context.setBusy(false);
    }
  }

  // RefreshFromGeneration adopts a newer server story and reports only live completions.
  async function refreshFromGeneration(revisionId: string, notify = true) {
    const base = context.acknowledged();
    if (
      !base ||
      base.revisionId === revisionId ||
      base.id !== context.latest().id
    )
      return;
    try {
      const next = await getProject(base.id);
      if (context.latest().id !== base.id) return;
      const current = context.acknowledged();
      if (!current || current.revisionId === next.revisionId) return;
      if (
        stableJSON(projectContent(context.latest())) !==
          stableJSON(projectContent(current)) ||
        context.pending()
      ) {
        context.setBlocked(true);
        message.warning("剧情已生成，但本地有未保存编辑；请先处理版本冲突");
        return;
      }
      context.acknowledge(next);
      context.applied(next);
      if (notify) message.success("剧情已生成到画布");
    } catch (error) {
      message.error(errorMessage(error));
    }
  }

  return { applyProposal, refreshFromGeneration };
}
