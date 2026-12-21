import { ART_ASSET_KIND, type ArtAssetKind } from "../enum/artAssets";
import { JOB_STATUS, MEDIA_TASK_KIND } from "../enum/jobs";
import type { AssetImageLink, ChatJob } from "../types/api";

export type ArtAsset = {
  id: string;
  name: string;
  kind: ArtAssetKind;
  description: string;
  versions: ChatJob[];
  selected?: ChatJob;
  outdated?: boolean;
};

// MergeAssetJobs keeps current pending image tasks without admitting unrelated historical media.
export function mergeAssetJobs(revisionId: string | undefined, effective: ChatJob[], jobs: ChatJob[]) {
  const merged = new Map(effective.map((job) => [job.id, job]));
  for (const job of jobs) {
    if (job.inputRevisionId === revisionId && job.kind === MEDIA_TASK_KIND.IMAGE && job.status !== JOB_STATUS.SUCCEEDED) merged.set(job.id, job);
  }
  return [...merged.values()].sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
}

// AvailableShotAssets lists each catalog asset once regardless of image completion or version selection.
export function availableShotAssets(links: AssetImageLink[]) {
  const assets = new Map<string, AssetImageLink>();
  for (const link of links) {
    if (!assets.has(link.assetId)) assets.set(link.assetId, link);
  }
  return [...assets.values()].sort((a, b) => a.kind.localeCompare(b.kind) || a.name.localeCompare(b.name, "zh-CN"));
}

// BuildArtAssets groups durable image-to-asset links by their stable identity.
export function buildArtAssets(revisionId: string | undefined, jobs: ChatJob[], selections: Record<string, string>, links: AssetImageLink[]) {
  const images = new Map(jobs.filter((job) => job.kind === MEDIA_TASK_KIND.IMAGE && (job.effectiveRevisionId || job.inputRevisionId) === revisionId).map((job) => [job.id, job]));
  const assets = new Map<string, ArtAsset>();
  for (const link of links) {
    const job = images.get(link.imageJobId);
    if (!job) continue;
    let asset = assets.get(link.assetId);
    if (!asset) {
      asset = { id: link.assetId, name: link.name || link.assetId, kind: link.kind || ART_ASSET_KIND.UNCLASSIFIED, description: "", versions: [] };
      assets.set(link.assetId, asset);
    }
    asset.versions.push(job);
  }
  for (const asset of assets.values()) {
    const selectedId = selections[asset.id];
    asset.selected = asset.versions.find((job) => job.id === selectedId && job.status === JOB_STATUS.SUCCEEDED)
      || [...asset.versions].reverse().find((job) => job.status === JOB_STATUS.SUCCEEDED);
    asset.outdated = asset.selected?.outdated;
  }
  return [...assets.values()].sort((a, b) => a.kind.localeCompare(b.kind) || a.name.localeCompare(b.name, "zh-CN"));
}
