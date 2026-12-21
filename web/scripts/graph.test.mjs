import test from "node:test";
import assert from "node:assert/strict";
import {
  computePositions,
  createsCycle,
  sceneOrder,
} from "../src/modules/workspace/utils/graph.ts";

const story = {
  start: { choices: [{ next: "left" }, { next: "right" }] },
  left: { choices: [{ next: "end" }] },
  right: { choices: [{ next: "end" }] },
  end: { choices: [] },
};

test("every branch advances to a later layout column, including merged routes", () => {
  const positions = computePositions(story);
  for (const [id, node] of Object.entries(story)) {
    for (const choice of node.choices || []) {
      assert.ok(story[choice.next], `Missing target ${choice.next}`);
      assert.ok(positions[choice.next].x > positions[id].x, `${id} -> ${choice.next} must advance`);
    }
  }
});

test("cycle detection rejects backwards links but accepts convergent branches", () => {
  assert.equal(createsCycle(story, "end", "start"), true);
  assert.equal(createsCycle(story, "start", "start"), true);
  assert.equal(createsCycle(story, "left", "end"), false);
});

test("scene numbering starts at the opening and preserves merged and detached scenes", () => {
  const unordered = {
    detached: { choices: [{ next: "missing" }] },
    end: { choices: [{ next: "start" }] },
    right: story.right,
    left: story.left,
    start: story.start,
  };
  assert.deepEqual(sceneOrder(unordered), ["start", "left", "right", "end", "detached"]);
  assert.deepEqual(sceneOrder({}), []);
});
