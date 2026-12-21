export const WORKSPACE_MODE = Object.freeze({
  EMPTY: "empty",
  DRAFT: "draft",
});
export const NODE_KIND = Object.freeze({ STORY: "story", ENDING: "ending" });
export const NODE_KIND_LABEL = Object.freeze({
  [NODE_KIND.STORY]: "剧情片段",
  [NODE_KIND.ENDING]: "人生结局",
});
export const EDITOR_TAB = Object.freeze({
  SCRIPT: "script",
  CHOICES: "choices",
});
export const EDITOR_TAB_LABEL = Object.freeze({
  [EDITOR_TAB.SCRIPT]: "剧情",
  [EDITOR_TAB.CHOICES]: "选择",
});
export const STORY_STYLE = Object.freeze({
  LIFE_SIMULATION: "life_sim",
});
export const STORY_STYLE_LABEL = Object.freeze({
  [STORY_STYLE.LIFE_SIMULATION]: "人生副本",
});

export const STORY_VIEW = { GALLERY: "gallery", GRAPH: "graph" } as const;
export type StoryView = (typeof STORY_VIEW)[keyof typeof STORY_VIEW];
export const STORY_VIEW_LABEL = {
  [STORY_VIEW.GALLERY]: "片段库",
  [STORY_VIEW.GRAPH]: "剧情图",
} as const;
