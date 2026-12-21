import test from "node:test";
import assert from "node:assert/strict";
import {
  cosyModel,
  directionLength,
  mergeVoices,
  preferredVoice,
  withSavedVoices,
} from "../src/modules/workspace/utils/cosyVoice.ts";
import { initialTimeline } from "../src/modules/workspace/utils/videoTimeline.ts";
import { patchSpan } from "../src/modules/workspace/utils/timelineEdit.ts";

const plus = "cosyvoice-v3.5-plus-vd-demo-123",
  flash = "cosyvoice-v3.5-flash-demo-456";
test("Bailian model matching and voice selection across project aliases", () => {
  assert.equal(cosyModel(plus).short, "Plus");
  assert.equal(cosyModel(flash).short, "Flash");
  assert.equal(cosyModel("cosyvoice-v3.5-plus"), undefined);
  assert.equal(cosyModel("cosyvoice-v3-plus-unrelated"), undefined);
  const shared = [
    { value: flash, label: "Flash" },
    { value: plus, label: "Plus" },
  ];
  assert.equal(preferredVoice(shared), plus);
  assert.equal(mergeVoices([shared[0]], shared).length, 2);
  assert.equal(preferredVoice([]), "yunxi");
});

test("a new timeline uses a shared voice, a saved timeline keeps its cast, editing direction invalidates only synthesized speech", () => {
  const media = { shots: [{ shotId: "a", id: "1", subtitle: "你好", durationSeconds: 3 }] };
  const s = initialTimeline("p", "n", media, [], plus);
  assert.equal(s.audio.narratorVoice, plus);
  const old = initialTimeline("p", "n", { ...media, videoFrames: s.frames, videoAudio: s.audio }, [], flash);
  assert.equal(old.audio.narratorVoice, plus);
  assert.equal(withSavedVoices([], old.audio)[0].value, plus);
  assert.equal(directionLength("慢一点。"), 7);
  const c = s.audio.edit.tracks.find((t) => t.kind === "voice");
  c.asset = "old.wav";
  const changed = patchSpan(s, c.id, { instruction: "慢一点。" });
  assert.equal(changed.audio.edit.tracks.find((t) => t.id === c.id).asset, undefined);
});
