import test from "node:test";
import assert from "node:assert/strict";
import { applySceneProposal } from "../src/modules/workspace/utils/sceneProposal.ts";

test("scene proposal changes copy while preserving graph targets and other fields", () => {
  const project = {
    revisionId: "r1",
    story: {
      start: {
        title: "Old",
        lines: ["Before"],
        poster: "kept",
        choices: [
          { id: "c1", text: "Old choice", next: "end", effect: { money: 1 } },
        ],
      },
      end: { title: "End" },
    },
  };
  const next = applySceneProposal(project, {
    baseRevisionId: "r1",
    nodeId: "start",
    title: "New",
    lines: ["After"],
    choiceTexts: [{ id: "c1", text: "New choice" }],
  });
  assert.equal(next.story.start.title, "New");
  assert.deepEqual(next.story.start.lines, ["After"]);
  assert.equal(next.story.start.choices[0].next, "end");
  assert.deepEqual(next.story.start.choices[0].effect, { money: 1 });
  assert.equal(next.story.start.poster, "kept");
  assert.deepEqual(next.story.end, project.story.end);
  assert.throws(
    () =>
      applySceneProposal(project, {
        baseRevisionId: "old",
        nodeId: "start",
        title: "Stale",
      }),
    /版本已变化/,
  );
  assert.throws(
    () =>
      applySceneProposal(project, {
        baseRevisionId: "r1",
        nodeId: "start",
        choiceTexts: [{ id: "missing", text: "Invalid" }],
      }),
    /选项文案建议无效/,
  );
});
