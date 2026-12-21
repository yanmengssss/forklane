export const CREATIVE_TAB = { MATERIALS: "materials", CHANGES: "changes", LEGACY: "legacy" } as const;
export const CREATIVE_TAB_LABEL = {
  [CREATIVE_TAB.MATERIALS]: "创作资料",
  [CREATIVE_TAB.CHANGES]: "变更记录",
  [CREATIVE_TAB.LEGACY]: "创作对话",
} as const;

export const PROJECT_EVENT_LABEL: Record<string, string> = {
  "project.created": "创建作品", "project.changed": "更新剧情", "layout.changed": "调整布局",
  "project.restored": "恢复剧情版本", "project.imported": "导入作品", "project.deleted": "删除作品",
  "deliverable.saved": "保存创作资料", "job.queued": "生成任务已排队", "job.running": "生成任务开始执行",
  "job.succeeded": "生成任务已完成", "job.failed": "生成任务失败", "job.cancelled": "生成任务已停止",
  created: "创建作品", changed: "更新剧情", layout: "调整布局",
  restored: "恢复剧情版本", deleted: "删除作品",
  project_created: "创建作品", content_changed: "更新剧情", layout_changed: "调整布局",
};

export const DELIVERABLE_SOURCE_LABEL: Record<string, string> = {
  external: "外部创作", codex: "AI 客户端", legacy: "原有对话", chat: "原有对话", "legacy-chat": "原有对话",
  imported: "导入的资料", "imported-outdated": "导入的历史资料",
};
