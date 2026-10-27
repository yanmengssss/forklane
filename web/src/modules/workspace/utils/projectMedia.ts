import { JOB_STATUS, MEDIA_TASK_KIND } from "../enum/jobs";
import type { ChatJob } from "../types/api";
import { mediaFileUrl } from "./taskPresentation";

export type ShotImage = { id: string; shotId: string; url: string; simulated: boolean; prompt?: string; subtitle?: string; durationSeconds?: number; referenceAssetIds?: string[] };
export type VideoFrame = { imageJobId: string; shotId?: string; subtitle?: string; durationSeconds: number };
export type NodeMedia = { posterUrl?: string; videoUrl?: string; videoFrames?: VideoFrame[]; videoImageJobIds?: string[]; videoOutdated?: boolean; captionsBurned?: boolean; imageCount: number; shots: ShotImage[] };

// CurrentAssetImages keeps the newest completed shot batch for each node in the active revision.
export function currentAssetImages(revisionId: string | undefined, jobs: ChatJob[]) {
  const batches: Record<string, string> = {};
  return jobs.filter((job) => {
    if (job.kind !== MEDIA_TASK_KIND.IMAGE || job.status !== JOB_STATUS.SUCCEEDED || job.inputRevisionId !== revisionId) return false;
    const nodeId = job.input?.nodeId;
    if (!nodeId || !job.input?.shotId) return true;
    const batch = job.input.batchId || job.input.sourceJobId || job.id;
    if (batches[nodeId] && batches[nodeId] !== batch) return false;
    batches[nodeId] = batch;
    return true;
  });
}

// ProjectMedia groups completed scene assets without treating reference images as node shots.
export function projectMedia(projectId: string, revisionId: string | undefined, jobs: ChatJob[]) {
  const byNode: Record<string, NodeMedia> = {};
  const imageBatch: Record<string, string> = {};
  const shotSeen: Record<string, Set<string>> = {};
  for (const job of jobs) {
    const nodeId = job.input?.nodeId;
    if (!nodeId || job.inputRevisionId !== revisionId || job.status !== JOB_STATUS.SUCCEEDED) continue;
    const media = byNode[nodeId] || { imageCount: 0, shots: [] };
    if (job.kind === MEDIA_TASK_KIND.IMAGE) {
      if (!job.input?.shotId) continue;
      const batch = job.input.batchId || job.input.sourceJobId || job.id;
      if (imageBatch[nodeId] && imageBatch[nodeId] !== batch) continue;
      imageBatch[nodeId] = batch;
      shotSeen[nodeId] ||= new Set();
      if (shotSeen[nodeId].has(job.input.shotId)) continue;
      shotSeen[nodeId].add(job.input.shotId);
      media.imageCount++;
      media.shots.push({ id: job.id, shotId: job.input.shotId, url: mediaFileUrl(projectId, job.id), simulated: !!job.result?.simulated, prompt: job.input.prompt, subtitle: job.input.subtitle, durationSeconds: job.input.durationSeconds, referenceAssetIds: job.input.referenceAssetIds });
      if (!media.posterUrl) media.posterUrl = mediaFileUrl(projectId, job.id);
    }
    if (job.kind === MEDIA_TASK_KIND.VIDEO && !media.videoUrl && (job.input?.imageJobIds?.length || 0) >= 2) {
      media.videoUrl = mediaFileUrl(projectId, job.id);
      media.videoFrames = job.input?.frames;
      media.videoImageJobIds = job.input?.imageJobIds;
      media.captionsBurned = job.result?.captionsBurned;
    }
    byNode[nodeId] = media;
  }
  for (const media of Object.values(byNode)) {
    media.shots.sort((a, b) => a.shotId.localeCompare(b.shotId, undefined, { numeric: true }));
    if (media.shots.length) media.posterUrl = media.shots[0].url;
    if (media.videoImageJobIds?.length && media.shots.length) media.videoOutdated = media.shots.some((shot) => !media.videoImageJobIds?.includes(shot.id));
  }
  return byNode;
}
