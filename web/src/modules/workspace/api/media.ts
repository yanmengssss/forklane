import { request } from "../../../utils/request";
import type { ChatJob, VideoAudio, VideoFrameInput } from "../types/api";
import type { ShotImage } from "../utils/projectMedia";
import { listChatJobs } from "./chat";
import { mergeAssetJobs } from "../utils/artAssets";

// ProjectPlayUrl links a saved story revision to its session-authenticated streaming player.
export function projectPlayUrl(projectId: string, revisionId: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/play?revisionId=${encodeURIComponent(revisionId)}`;
}

// ListProjectMedia loads media that the server explicitly associates with the current revision.
export async function listProjectMedia(projectId: string) {
  return (await request.get<{ items: ChatJob[] }>(`/projects/${encodeURIComponent(projectId)}/media`)).items;
}

// ListAssetJobs combines inherited completed media with unfinished image tasks from the current revision.
export async function listAssetJobs(projectId: string, revisionId?: string) {
  const [effective, jobs] = await Promise.all([listProjectMedia(projectId), listChatJobs(projectId)]);
  return mergeAssetJobs(revisionId, effective, jobs);
}

// RenderNodeVideo submits every selected frame, including repeated images in edited timelines.
export async function renderNodeVideo(
  projectId: string,
  revisionId: string,
  nodeId: string,
  shots: ShotImage[],
  key: string,
  audio?: VideoAudio,
  customFrames?: VideoFrameInput[],
) {
  const frames: VideoFrameInput[] = customFrames?.length
    ? customFrames.map((frame) => ({
        ...frame,
        subtitle: (frame.subtitle || "").slice(0, 200),
        durationSeconds: Math.min(10, Math.max(1, Math.round(frame.durationSeconds || 4))),
      }))
    : shots.map((shot) => ({
        imageJobId: shot.id,
        shotId: shot.shotId,
        subtitle: (shot.subtitle || "").slice(0, 200),
        durationSeconds: Math.min(10, Math.max(1, Math.round(shot.durationSeconds || 4))),
      }));
  return (
    await request.post<{ run: ChatJob }>(
      `/projects/${encodeURIComponent(projectId)}/generation-runs`,
      {
        mode: "video",
        inputRevisionId: revisionId,
        nodeId,
        imageJobIds: frames.map((frame) => frame.imageJobId),
        secondsPerImage: 4,
        frames,
        ...(audio ? { audio } : {}),
      },
      { headers: { "Idempotency-Key": key } },
    )
  ).run;
}
