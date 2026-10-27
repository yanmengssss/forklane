import { STORY_STYLE, WORKSPACE_MODE } from "../enum/workspace";
import type { Project } from "../types/project";

// CreateEmptyProject returns an unsaved form before server project creation.
export function createEmptyProject(): Project {
  return {
    id: "local",
    title: "未命名作品",
    theme: "",
    style: STORY_STYLE.LIFE_SIMULATION,
    mode: WORKSPACE_MODE.EMPTY,
    story: {},
    positions: {},
  };
}

// CreateDraftProject creates an editable opening scene without inventing story content.
export function createDraftProject(theme: string, style: string): Project {
  const title = theme.trim();
  return {
    id: "local",
    title,
    theme: title,
    style,
    mode: WORKSPACE_MODE.DRAFT,
    positions: {},
    story: { start: { title, chapter: "", lines: [], shots: [], choices: [] } },
  };
}

export { computePositions, analyzeStory, createsCycle } from "./graph";
