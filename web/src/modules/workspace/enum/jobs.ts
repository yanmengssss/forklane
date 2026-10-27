export const JOB_STATUS = Object.freeze({
  QUEUED: "queued",
  DISPATCHING: "dispatching",
  RUNNING: "running",
  SUCCEEDED: "succeeded",
  FAILED: "failed",
  CANCELLED: "cancelled",
});
export const JOB_STATUS_LABEL = Object.freeze({
  queued: "排队中",
  dispatching: "准备执行",
  running: "任务运行中",
  succeeded: "已完成",
  failed: "任务失败",
  cancelled: "已取消",
});
export const TERMINAL_JOB_STATUSES: readonly string[] = [
  JOB_STATUS.SUCCEEDED,
  JOB_STATUS.FAILED,
  JOB_STATUS.CANCELLED,
];
export const MEDIA_TASK_KIND = Object.freeze({ IMAGE: "image", VIDEO: "video" });
export const CHAT_JOB_KIND = "chat";
