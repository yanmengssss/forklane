import { JOB_STATUS, MEDIA_TASK_KIND } from "../enum/jobs";
import type { ChatJob, VideoAudio, VideoFrameInput } from "../types/api";
import { mediaFileUrl } from "./taskPresentation";
import type { CreativeDeliverable } from "../types/creative";

export type ShotImage = { id: string; shotId: string; url: string; simulated: boolean; outdated?: boolean; prompt?: string; subtitle?: string; durationSeconds?: number; referenceAssetIds?: string[] };
export type VideoFrame = VideoFrameInput;
export type NodeMedia = { posterUrl?: string; videoUrl?: string; videoFrames?: VideoFrame[]; videoImageJobIds?: string[]; videoAudio?: VideoAudio; videoOutdated?: boolean; outdated?: boolean; captionsBurned?: boolean; imageCount: number; shots: ShotImage[] };

// CurrentAssetImages keeps the newest completed shot batch for each node in the active revision.
export function currentAssetImages(revisionId: string | undefined, jobs: ChatJob[]) {
  const batches: Record<string, string> = {};
  return jobs.filter((job) => {
    if (job.kind !== MEDIA_TASK_KIND.IMAGE || job.status !== JOB_STATUS.SUCCEEDED || (job.effectiveRevisionId || job.inputRevisionId) !== revisionId) return false;
    const nodeId = job.input?.nodeId;
    if (!nodeId || !job.input?.shotId) return true;
    const batch = job.input.batchId || job.input.sourceJobId || job.id;
    if (batches[nodeId] && batches[nodeId] !== batch) return false;
    batches[nodeId] = batch;
    return true;
  });
}

// StoryboardOrder reads the newest applicable board for each node without trusting external document shapes.
function storyboardOrder(documents: CreativeDeliverable[], projectId: string, revisionId?: string) {
  const result = new Map<string, Map<string, number>>();
  for (const doc of documents) {
    if (doc.projectId !== projectId || doc.revisionId !== revisionId || doc.outdated || doc.kind !== "storyboarding") continue;
    const boards = doc.content.nodeBoards;
    if (!boards || typeof boards !== "object") continue;
    for (const [id, board] of Object.entries(boards)) {
      if (result.has(id) || !Array.isArray(board?.shots)) continue;
      const order = new Map<string, number>();
      for (const shot of board.shots) {
        if (typeof shot?.shotId === "string" && !order.has(shot.shotId)) order.set(shot.shotId, order.size);
      }
      if (order.size) result.set(id, order);
    }
  }
  return result;
}

// ProjectMedia groups the latest scene batches in storyboard order and keeps explicit covers separate.
export function projectMedia(projectId: string, revisionId: string | undefined, jobs: ChatJob[], documents: CreativeDeliverable[] = []) {
  const orders = storyboardOrder(documents, projectId, revisionId);
  const byNode: Record<string, NodeMedia> = {};
  const imageBatch: Record<string, string> = {};
  const shotSeen: Record<string, Set<string>> = {};
  const importedCovers = new Set<string>();
  for (const job of jobs) {
    const nodeId = job.input?.nodeId;
    if (!nodeId || (job.effectiveRevisionId || job.inputRevisionId) !== revisionId || job.status !== JOB_STATUS.SUCCEEDED) continue;
    const media = byNode[nodeId] || { imageCount: 0, shots: [] };
    if (job.kind === MEDIA_TASK_KIND.IMAGE) {
      if (!job.input?.shotId) {
        if (job.result?.origin === "imported" && !importedCovers.has(nodeId)) {
          media.posterUrl = mediaFileUrl(projectId, job);
          importedCovers.add(nodeId);
          media.outdated ||= job.outdated;
          byNode[nodeId] = media;
        }
        continue;
      }
      const batch = job.input.batchId || job.input.sourceJobId || job.id;
      if (imageBatch[nodeId] && imageBatch[nodeId] !== batch) continue;
      imageBatch[nodeId] = batch;
      shotSeen[nodeId] ||= new Set();
      if (shotSeen[nodeId].has(job.input.shotId)) continue;
      shotSeen[nodeId].add(job.input.shotId);
      media.imageCount++;
      media.shots.push({ id: job.id, shotId: job.input.shotId, url: mediaFileUrl(projectId, job), simulated: !!job.result?.simulated, outdated: job.outdated, prompt: job.input.prompt, subtitle: job.input.subtitle, durationSeconds: job.input.durationSeconds, referenceAssetIds: job.input.referenceAssetIds });
      media.outdated ||= job.outdated;
      if (!media.posterUrl) media.posterUrl = mediaFileUrl(projectId, job);
    }
    if (job.kind === MEDIA_TASK_KIND.VIDEO && !media.videoUrl && (job.input?.audio?.edit || (job.input?.imageJobIds?.length || 0) >= 2 || job.result?.origin === "imported")) {
      media.videoUrl = mediaFileUrl(projectId, job);
      media.videoOutdated = Boolean(job.outdated || job.result?.simulated || job.result?.usesSimulatedImages);
      media.videoFrames = job.input?.frames;
      media.videoImageJobIds = job.input?.imageJobIds;
      media.videoAudio = job.input?.audio;
      media.captionsBurned = job.result?.captionsBurned;
      media.outdated ||= job.outdated;
    }
    byNode[nodeId] = media;
  }
  for (const [nodeId, media] of Object.entries(byNode)) {
    const order = orders.get(nodeId);
    media.shots.sort((a, b) =>
      (order?.get(a.shotId) ?? Infinity) - (order?.get(b.shotId) ?? Infinity) ||
      a.shotId.localeCompare(b.shotId, undefined, { numeric: true }),
    );
    if (media.shots.length && !importedCovers.has(nodeId)) media.posterUrl = media.shots[0].url;
    if (media.videoImageJobIds?.length && media.videoAudio?.edit) {
      const current = new Set(media.shots.map((shot) => shot.id));
      media.videoOutdated ||= media.videoImageJobIds.some((id) => !current.has(id));
    } else if (media.videoImageJobIds?.length && media.shots.length) {
      media.videoOutdated ||= media.shots.some((shot) => !media.videoImageJobIds?.includes(shot.id));
    }
  }
  return byNode;
}
