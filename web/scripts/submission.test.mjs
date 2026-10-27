import test from "node:test";
import assert from "node:assert/strict";
import {
  createSubmissionJournal,
  persistSnapshot,
} from "../src/modules/workspace/utils/projectSubmission.ts";

// Draft creates a small editable project fixture for persistence scenarios.
function draft() {
  return {
    id: "local",
    title: "before",
    theme: "test",
    style: "comic",
    mode: "draft",
    story: { start: { lines: [], choices: [] } },
    positions: {},
  };
}

test("unknown create replays its original key before applying newer edits", async () => {
  const journal = createSubmissionJournal();
  const calls = [];
  let created;
  let acknowledged = null;
  const api = {
    async create(id, payload, key) {
      calls.push({ kind: "create", payload, key });
      if (!created) {
        created = {
          ...payload,
          id: "server-1",
          revisionId: "r1",
          layoutVersion: 0,
        };
        throw new Error("response lost");
      }
      return created;
    },
    async content(id, payload, key) {
      calls.push({ kind: "content", payload, key });
      return { ...created, ...payload, revisionId: "r2" };
    },
    async layout() {
      throw new Error("unexpected layout write");
    },
  };
  await assert.rejects(
    persistSnapshot(draft(), acknowledged, journal, api, (value) => {
      acknowledged = value;
    }),
  );
  const newer = { ...draft(), title: "after" };
  const result = await persistSnapshot(
    newer,
    acknowledged,
    journal,
    api,
    (value) => {
      acknowledged = value;
    },
  );
  assert.equal(result.id, "server-1");
  assert.equal(result.title, "after");
  assert.equal(calls[0].key, calls[1].key);
  assert.equal(calls[1].payload.title, "before");
  assert.notEqual(calls[1].key, calls[2].key);
  assert.equal(calls[2].payload.baseRevisionId, "r1");
  assert.equal(journal.read(), null);
});

test("content timeout recovers the old revision before saving fresh content and layout", async () => {
  const journal = createSubmissionJournal();
  const base = { ...draft(), id: "p", revisionId: "r1", layoutVersion: 2 };
  let ack = base;
  let fail = true;
  const keys = [];
  const api = {
    async content(id, payload, key) {
      keys.push(key);
      if (fail) {
        fail = false;
        throw new Error("timeout");
      }
      return {
        ...base,
        ...payload,
        revisionId: payload.title === "first" ? "r2" : "r3",
      };
    },
    async layout(id, payload) {
      assert.equal(payload.baseLayoutVersion, 2);
      return { ...base, positions: payload.positions, layoutVersion: 3 };
    },
  };
  await assert.rejects(
    persistSnapshot({ ...base, title: "first" }, ack, journal, api, (value) => {
      ack = value;
    }),
  );
  const result = await persistSnapshot(
    { ...base, title: "second", positions: { start: { x: 9, y: 4 } } },
    ack,
    journal,
    api,
    (value) => {
      ack = value;
    },
  );
  assert.equal(keys[0], keys[1]);
  assert.notEqual(keys[1], keys[2]);
  assert.equal(result.revisionId, "r3");
  assert.equal(result.layoutVersion, 3);
  assert.equal(result.positions.start.x, 9);
});

test("unresolved in-memory write is retried and definitive 400 clears it", async () => {
  const journal = createSubmissionJournal();
  journal.write({
    kind: "create",
    sourceId: "local",
    projectId: "local",
    key: "same-key",
    payload: draft(),
  });
  assert.equal(journal.read().key, "same-key");
  await assert.rejects(
    persistSnapshot(
      draft(),
      null,
      journal,
      {
        create: async () => {
          throw Object.assign(new Error("bad request"), { status: 400 });
        },
      },
      () => {},
    ),
  );
  assert.equal(journal.read(), null);
});

