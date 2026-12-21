import { CHAT_JOB_KIND, MEDIA_TASK_KIND } from "../enum/jobs";
import { CREATIVE_TASK } from "../enum/assistant";
import type { ChatJob } from "../types/api";

// IsLongTaskJob includes durable scoped creation jobs and their media work.
export function isLongTaskJob(job: ChatJob) {
  const task = job.input?.context?.task;
  return job.kind === MEDIA_TASK_KIND.IMAGE || job.kind === MEDIA_TASK_KIND.VIDEO ||
    (job.kind === CHAT_JOB_KIND && (task === CREATIVE_TASK.STORYBOARD || task === CREATIVE_TASK.VIDEO));
}

// TaskTitle chooses a short recognizable name from the persisted job request.
export function taskTitle(job: ChatJob) {
  if (job.kind === MEDIA_TASK_KIND.IMAGE)
    return `图片 · ${job.input?.assetId || job.input?.prompt || "未命名素材"}`;
  if (job.kind === MEDIA_TASK_KIND.VIDEO) return `视频 · ${job.input?.assetId || "节点视频"}`;
  if (job.kind === CHAT_JOB_KIND && job.input?.context?.task === CREATIVE_TASK.STORYBOARD) return `分镜制作 · ${job.input?.context?.scope === "all" ? "全作品" : job.input?.context?.nodeId || "当前节点"}`;
  if (job.kind === CHAT_JOB_KIND && job.input?.context?.task === CREATIVE_TASK.VIDEO) return `视频制作 · ${job.input?.context?.scope === "all" ? "全作品" : job.input?.context?.nodeId || "当前节点"}`;
  return job.input?.content || "创作任务";
}

// MediaFileUrl uses the authorized OSS proxy for both current and legacy media.
export function mediaFileUrl(projectId: string, job: string | Pick<ChatJob, "id" | "result">) {
  const jobId = typeof job === "string" ? job : job.id;
  return `/api/v1/projects/${encodeURIComponent(projectId)}/generation-runs/${encodeURIComponent(jobId)}/file`;
}
