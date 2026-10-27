import { request } from "../../../utils/request";
import type { AssetImageLink, ChatJob } from "../types/api";

// ListAssetLinks reads every saved image-to-asset prompt association.
export async function listAssetLinks(projectId: string) {
  return (await request.get<{ items: AssetImageLink[] }>(`/projects/${projectId}/art-assets/images`)).items;
}

// MarkAssetImage checks a completed image into the reusable asset catalog.
export async function markAssetImage(projectId: string, imageJobId: string, kind: AssetImageLink["kind"], name: string) {
  return (await request.put<{ asset: AssetImageLink }>(`/projects/${projectId}/art-assets/images/${imageJobId}`, { kind, name })).asset;
}

// UnmarkAssetImage removes the catalog association while keeping the image task.
export async function unmarkAssetImage(projectId: string, imageJobId: string) {
  await request.delete(`/projects/${projectId}/art-assets/images/${imageJobId}`);
}

// ListAssetSelections reads chosen reference image versions for the current project revision.
export async function listAssetSelections(projectId: string) {
  return (await request.get<{ items: Record<string, string> }>(`/projects/${projectId}/art-assets/selections`)).items;
}

// GenerateAssetVersion submits an edited prompt as a new version of an art asset.
export async function generateAssetVersion(projectId: string, assetId: string, sourceImageId: string, prompt: string, key: string) {
  return (await request.post<{ run: ChatJob }>(
    `/projects/${projectId}/art-assets/${encodeURIComponent(assetId)}/versions`,
    { sourceImageId, prompt },
    { headers: { "Idempotency-Key": key } },
  )).run;
}

// SelectAssetVersion makes one completed image the chosen reference for an art asset.
export async function selectAssetVersion(projectId: string, assetId: string, imageJobId: string) {
  await request.put(`/projects/${projectId}/art-assets/${encodeURIComponent(assetId)}/selection`, { imageJobId });
}
