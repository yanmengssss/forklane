import test from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ShotReferencePicker } from "../src/modules/workspace/components/ShotReferencePicker.tsx";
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

test("storyboard checkbox state follows shot asset IDs even without image selections", () => {
  const assets = [
    { assetId: "hero", imageJobId: "pending-hero", kind: "character", name: "主角", prompt: "portrait" },
    { assetId: "harbor", imageJobId: "pending-harbor", kind: "location", name: "港口", prompt: "scene" },
  ];
  const html = renderToStaticMarkup(createElement(ShotReferencePicker, {
    shotId: "s1", assets, selectedIds: ["hero"], onChange: () => {},
  }));
  assert.match(html, /<button(?=[^>]*id="shot-ref-s1-hero")(?=[^>]*aria-checked="true")[^>]*>/);
  assert.match(html, /<button(?=[^>]*id="shot-ref-s1-harbor")(?=[^>]*aria-checked="false")[^>]*>/);
});
