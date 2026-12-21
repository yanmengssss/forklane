import test from "node:test";
import assert from "node:assert/strict";
import { externalSyncDecision } from "../src/modules/workspace/utils/externalSync.ts";
import { projectMedia } from "../src/modules/workspace/utils/projectMedia.ts";
import { buildArtAssets, mergeAssetJobs } from "../src/modules/workspace/utils/artAssets.ts";

const project = { id: "p1", title: "作品", theme: "", style: "life_sim", mode: "", story: { start: { title: "开始", lines: ["旧台词"] } }, positions: { start: { x: 10, y: 20 } }, revisionId: "r1", layoutVersion: 1 };
const incoming = { ...project, revisionId: "r2", story: { start: { title: "开始", lines: ["AI 客户端 修改"] } } };

test("external changes adopt only a clean and idle editor", () => {
  assert.equal(externalSyncDecision(project, project, incoming, false, false), "adopt");
  assert.equal(externalSyncDecision(project, project, incoming, true, false), "wait");
  assert.equal(externalSyncDecision(project, project, incoming, false, true), "wait");
});

test("unsaved story and layout changes survive a remote update", () => {
  assert.equal(externalSyncDecision({ ...project, title: "本地修改" }, project, incoming, false, false), "conflict");
  assert.equal(externalSyncDecision({ ...project, positions: { start: { x: 44, y: 20 } } }, project, incoming, false, false), "conflict");
  assert.equal(externalSyncDecision({ ...project, id: "other" }, project, incoming, false, false), "ignore");
});

test("matching server versions do not overwrite local changes", () => {
  assert.equal(externalSyncDecision({ ...project, title: "本地修改" }, project, project, false, false), "unchanged");
  assert.equal(externalSyncDecision(project, project, { ...project, layoutVersion: 2 }, false, false), "adopt");
});

const inherited = { id: "image1", projectId: "p1", kind: "image", status: "succeeded", inputRevisionId: "r1", effectiveRevisionId: "r2", outdated: true, input: { nodeId: "start", shotId: "shot1", batchId: "batch1" }, result: {} };

test("only server-associated inherited media remain visible after a story revision", () => {
  const result = projectMedia("p1", "r2", [inherited, { ...inherited, id: "unrelated", effectiveRevisionId: undefined, input: { nodeId: "other", shotId: "shot1" } }]);
  assert.equal(result.start.imageCount, 1);
  assert.equal(result.start.outdated, true);
  assert.equal(result.start.shots[0].outdated, true);
  assert.equal(result.other, undefined);
});

test("asset catalog preserves explicit inherited image selection", () => {
  const links = [{ imageJobId: "image1", assetId: "hero", kind: "character", name: "主角", prompt: "portrait" }];
  const assets = buildArtAssets("r2", [inherited], { hero: "image1" }, links);
  assert.equal(assets.length, 1);
  assert.equal(assets[0].selected.id, "image1");
  assert.equal(assets[0].outdated, true);
  assert.equal(buildArtAssets("r3", [inherited], {}, links).length, 0);
});

test("asset polling preserves pending work without importing unrelated historical media", () => {
  const pending = { ...inherited, id: "pending", status: "queued", inputRevisionId: "r2", effectiveRevisionId: undefined, createdAt: "2026-11-26T12:00:00Z" };
  const result = mergeAssetJobs("r2", [inherited], [pending, { ...pending, id: "old-pending", inputRevisionId: "r0" }, { ...inherited, id: "unrelated", effectiveRevisionId: undefined }]);
  assert.deepEqual(new Set(result.map((job) => job.id)), new Set(["image1", "pending"]));
});

test("imported node video plays without synthetic source-image jobs", () => {
  const video = { id: "video1", projectId: "p1", kind: "video", status: "succeeded", inputRevisionId: "r2", input: { nodeId: "start" }, result: { origin: "imported" } };
  assert.match(projectMedia("p1", "r2", [video]).start.videoUrl, /video1\/file$/);
  assert.equal(projectMedia("p1", "r2", [{ ...video, result: {} }]).start.videoUrl, undefined);
});

test("imported node cover is visible without becoming a storyboard shot", () => {
  const image = { id: "cover1", projectId: "p1", kind: "image", status: "succeeded", inputRevisionId: "r2", input: { nodeId: "start" }, result: { origin: "imported" } };
  const media = projectMedia("p1", "r2", [image]).start;
  assert.match(media.posterUrl, /cover1\/file$/);
  assert.equal(media.imageCount, 0);
  assert.equal(media.shots.length, 0);
});

test("an inherited video or simulated source is never counted as current footage", () => {
  const video = { id: "v", projectId: "p1", kind: "video", status: "succeeded", inputRevisionId: "r2", input: { nodeId: "start", imageJobIds: ["a", "b"] } };
  for (const job of [{ ...video, outdated: true }, { ...video, result: { usesSimulatedImages: true } }]) {
    const media = projectMedia("p1", "r2", [job, { ...inherited, id: "a", outdated: false }]).start;
    assert.equal(media.videoOutdated, true);
    assert.match(media.videoUrl, /v\/file$/);
  }
});

test("storyboard order wins across partial documents without losing extra shots", () => {
  const jobs = ["a", "b", "c", "10", "2"].map((id) => ({
    ...inherited, id, input: { ...inherited.input, shotId: id }, outdated: false,
  }));
  const doc = { projectId: "p1", revisionId: "r2", kind: "storyboarding" };
  const boards = [
    { ...doc, content: { nodeBoards: { start: { shots: 4 } } } },
    { ...doc, content: { nodeBoards: { end: { shots: [{ shotId: "a" }] } } } },
    { ...doc, content: { nodeBoards: { start: { shots: [{ shotId: "c" }, { shotId: "b" }] } } } },
    { ...doc, content: { nodeBoards: { start: { shots: [{ shotId: "a" }] } } } },
  ];
  const result = projectMedia("p1", "r2", jobs, boards).start;
  assert.deepEqual(result.shots.map((s) => s.shotId), ["c", "b", "2", "10", "a"]);
  assert.match(result.posterUrl, /\/c\/file$/);
});
