import test from "node:test";
import assert from "node:assert/strict";
import { summarizeProduction } from "../src/modules/workspace/utils/productionProgress.ts";

const baseProject = {
  id: "proj-1",
  title: "雨夜海港",
  revisionId: "rev-2",
  style: "life_sim",
  story: {
    start: { title: "开场", text: "雨夜。", choices: [{ id: "c1", text: "前进", next: "end" }] },
    end: { title: "结局", text: "天亮了。", ending: true },
  },
  positions: {},
};

test("production summary recommends pilot node when art is locked and no shots exist", () => {
  const summary = summarizeProduction(
    baseProject,
    [{ id: "art-1", kind: "art-direction", revisionId: "rev-2", source: "external", createdAt: "2026-12-10T00:00:00Z", content: {}, outdated: false }],
    {},
  );
  assert.equal(summary.percent, 40);
  assert.equal(summary.stages[1].state, "done");
  assert.match(summary.nextHint, /样板间/);
  assert.match(summary.nextAiPrompt, /nodeId="start"/);
});

test("production summary prompts carry_forward_deliverable when art-direction is outdated", () => {
  const summary = summarizeProduction(
    baseProject,
    [{ id: "art-1", kind: "art-direction", revisionId: "rev-1", source: "external", createdAt: "2026-12-10T00:00:00Z", content: {}, outdated: true }],
    {},
  );
  assert.match(summary.nextAiPrompt, /carry_forward_deliverable/);
});

test("production summary detects nodes ready to render video directly in UI", () => {
  const shot = (id) => ({ id, shotId: id, url: `/img/${id}`, simulated: false });
  const summary = summarizeProduction(
    baseProject,
    [{ id: "art-1", kind: "art-direction", revisionId: "rev-2", source: "external", createdAt: "2026-12-10T00:00:00Z", content: {}, outdated: false }],
    {
      start: { imageCount: 2, shots: [shot("s01"), shot("s02")], videoUrl: "/v/start" },
      end: { imageCount: 2, shots: [shot("s01"), shot("s02")] },
    },
  );
  assert.deepEqual(summary.missingShotNodeIds, []);
  assert.deepEqual(summary.readyToRenderNodeIds, ["end"]);
  assert.equal(summary.percent, 88);
  assert.match(summary.nextHint, /一键合成视频/);
});

test("the full player requires all current videos even when a node has inherited shots", () => {
  const start = { videoUrl: "/v/start", shots: [], imageCount: 0 };
  const end = { videoUrl: "/v/end", shots: [{ outdated: true }, { simulated: true }], imageCount: 2 };
  const incomplete = summarizeProduction(baseProject, [], { start, end: { ...end, videoOutdated: true } });
  assert.equal(incomplete.canPlay, false);
  assert.deepEqual(incomplete.missingShotNodeIds, ["start", "end"]);
  assert.equal(summarizeProduction(baseProject, [], { start, end }).canPlay, true);
});
