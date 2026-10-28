import test from "node:test";
import assert from "node:assert/strict";
import { availableShotAssets } from "../src/modules/workspace/utils/artAssets.ts";

test("storyboard lists every catalog asset once without image selection data", () => {
  const links = [
    { assetId: "hero", imageJobId: "hero-v1", kind: "character", name: "主角", prompt: "portrait" },
    { assetId: "harbor", imageJobId: "harbor-v2", kind: "location", name: "港口", prompt: "scene" },
    { assetId: "harbor", imageJobId: "harbor-v1", kind: "location", name: "港口", prompt: "scene" },
  ];
  const assets = availableShotAssets(links);
  assert.equal(assets.length, 2);
  assert.deepEqual(assets.map((asset) => asset.assetId).sort(), ["harbor", "hero"]);
});
