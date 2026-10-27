import test from "node:test";
import assert from "node:assert/strict";
import { validateEnvelope, ApiError } from "../src/utils/request.ts";
import {
  stableJSON,
  withChoiceIds,
} from "../src/modules/workspace/utils/projectData.ts";

test("REST rejects failed HTTP and mismatched body statuses", () => {
  for (const response of [
    { status: 400, data: { code: 400, data: {}, msg: "conflict" } },
    { status: 200, data: { code: 500, data: {}, msg: "failed" } },
    { status: 200, data: { code: 200, data: [] } },
  ]) {
    assert.throws(() => validateEnvelope(response), ApiError);
  }
  assert.deepEqual(
    validateEnvelope({
      status: 200,
      data: { code: 200, data: { project: { id: "p" } } },
    }),
    { project: { id: "p" } },
  );
});

test("content comparisons ignore server object key ordering without ignoring edits", () => {
  assert.equal(
    stableJSON({ b: 1, a: { y: 2, x: 3 } }),
    stableJSON({ a: { x: 3, y: 2 }, b: 1 }),
  );
  assert.notEqual(
    stableJSON({ lines: ["a", "b"] }),
    stableJSON({ lines: ["b", "a"] }),
  );
});

test("choice IDs are assigned once without mutating existing drafts", () => {
  const original = {
    story: {
      start: { choices: [{ text: "next", next: "end" }] },
      end: { ending: "done" },
    },
  };
  const assigned = withChoiceIds(original);
  assert.ok(assigned.story.start.choices[0].id);
  assert.equal(original.story.start.choices[0].id, undefined);
  assert.equal(
    withChoiceIds(assigned).story.start.choices[0].id,
    assigned.story.start.choices[0].id,
  );
});
