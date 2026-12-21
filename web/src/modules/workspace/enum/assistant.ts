export const CHAT_ROLE = Object.freeze({
  USER: "user",
  ASSISTANT: "assistant",
});
export const CREATIVE_SCOPE = {
  ALL: "all",
  NODE: "node",
} as const;
export const CREATIVE_TASK = {
  STORYBOARD: "storyboard",
  VIDEO: "video",
  ASSETS: "assets",
} as const;
export const CHAT_ROLE_LABEL = Object.freeze({
  [CHAT_ROLE.USER]: "你",
  [CHAT_ROLE.ASSISTANT]: "星语",
});

export const CHAT_SUGGESTIONS = [
  "根据作品主题生成完整的分支故事并写入画布",
  "让开头更有悬念",
  "为当前片段补充一个选择",
];

export const CHAT_ROLE_DELIVERABLE_LABELS: Record<string, Record<string, string>> = {
  "story-planning": {
    storyBible: "故事设定",
    characters: "人物",
    beats: "剧情节拍",
    branchPlan: "分支规划",
    endingGoals: "结局目标",
  },
  screenplay: { title: "剧本名称", transcripts: "台词与旁白", storyDraft: "剧本草稿", continuityNotes: "连续性说明" },
  "art-direction": {
    styleGuide: "画风",
    characterSheets: "角色设定",
    locationSheets: "场景设定",
    propSheets: "道具设定",
    referencePlan: "参考图计划",
    imagePrompts: "生图提示词",
  },
  "asset-generation": { assetPrompts: "资产生图提示词" },
  storyboarding: {
    nodeBoards: "节点分镜",
    assetReferences: "素材引用",
    audioCues: "声音提示",
  },
  "video-production": { videoPlans: "视频制作计划" },
};

export const CHAT_AGENT_LABELS: Record<string, string> = {
  "story-planning": "故事策划",
  screenplay: "剧本",
  "art-direction": "美术设定",
  "asset-generation": "资产生成",
  storyboarding: "分镜",
  "video-production": "视频制作",
};
