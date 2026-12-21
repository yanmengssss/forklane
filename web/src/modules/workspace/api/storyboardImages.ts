import { request } from "../../../utils/request";
import type { ChatJob } from "../types/api";

// GenerateShotVersion queues a revised image prompt for one saved storyboard frame.
export async function generateShotVersion(
  projectId: string,
  imageJobId: string,
  prompt: string,
  referenceAssetIds: string[],
  key: string,
  preserveComposition = false,
) {
  return (await request.post<{ run: ChatJob }>(
    `/projects/${projectId}/storyboard-images/${imageJobId}/versions`,
    { prompt, referenceAssetIds, preserveComposition },
    { headers: { "Idempotency-Key": key } },
  )).run;
}
