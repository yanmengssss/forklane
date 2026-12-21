import test from "node:test";
import assert from "node:assert/strict";
import { initialTimeline, duration, slices, checkTimeline } from "../src/modules/workspace/utils/videoTimeline.ts";
import {
  changeVoiceDefault,
  trimOverflow,
  divideOrCopy,
  removeSlice,
  resizeOrMove,
  patchSpan,
  reorder,
  patchPicture,
} from "../src/modules/workspace/utils/timelineEdit.ts";

// Sample returns a storyboard longer than the legacy twelve-frame limit.
function sample() {
  const shots = Array.from({ length: 23 }, (_, i) => ({
    id: String(i),
    shotId: "shot" + i,
    subtitle: ["陆七，收了钱", "你就得送我过河", "范叔，你都死了三天了"][i] || "",
    durationSeconds: 2,
  }));
  return initialTimeline("p", "n", { shots }, ["老范　陆七，收了钱，你就得送我过河。", "你　范叔，你都死了三天了。"]);
}

test("23 shots keep a continuous utterance and independent captions", () => {
  const s = sample();
  assert.equal(s.frames.length, 23);
  assert.equal(duration(s), 46000);
  assert.equal(checkTimeline(s), "");
  const voices = s.audio.edit.tracks.filter((t) => t.kind === "voice");
  assert.equal(voices.length, 2);
  assert.equal(voices[0].durationMs, 4000);
  assert.equal(voices[0].speaker, "老范");
  assert.equal(voices[0].text, "陆七，收了钱，你就得送我过河。");
  assert.equal(s.audio.edit.tracks.filter((t) => t.kind === "subtitle").length, 3);
});

test("moving or editing independent regions leaves pictures untouched", () => {
  const s = sample(),
    voice = slices(s).find((c) => c.kind === "voice");
  const moved = resizeOrMove(s, voice, "move", 1275, 0, 0);
  assert.equal(slices(moved).find((i) => i.id === voice.id).startMs, 1275);
  assert.deepEqual(moved.frames, s.frames);
  const uploaded = patchSpan(s, voice.id, { asset: "test" });
  const sub = s.audio.edit.tracks.find((c) => c.kind === "subtitle");
  const changed = patchSpan(uploaded, sub.id, { text: "改字幕" });
  assert.equal(changed.audio.edit.tracks.find((c) => c.id === voice.id).asset, "test");
  assert.equal(
    patchSpan(changed, voice.id, { pitch: "+10Hz" }).audio.edit.tracks.find((c) => c.id === voice.id).asset,
    undefined,
  );
});

test("split, repeat, reorder and delete use unique independent IDs", () => {
  const s = sample(),
    item = slices(s)[0];
  const split = divideOrCopy(s, item, 845);
  assert.equal(split.state.frames[1].durationMs, 1155);
  assert.equal(duration(split.state), duration(s));
  assert.equal(split.state.frames[1].imageJobId, s.frames[0].imageJobId);
  const copy = divideOrCopy(s, item, 0, true);
  assert.equal(copy.state.frames.length, 24);
  const moved = reorder(copy.state, copy.id, 6);
  assert.equal(moved.frames[6].clipId, copy.id);
  assert.equal(duration(removeSlice(moved, slices(moved)[6])), duration(s));
  assert.equal(checkTimeline(patchPicture(s, item.id, { durationMs: 4245 })), "");
});

test("audio trim and split preserve original offsets and enforce bounds", () => {
  const s = sample(),
    music = slices(s).find((i) => i.kind === "bgm");
  const trimmed = resizeOrMove(s, music, "left", 1082, 0, 0);
  const item = slices(trimmed).find((c) => c.kind === "bgm");
  assert.equal(item.span.offsetMs, 1082);
  const cut = divideOrCopy(trimmed, item, 2000);
  assert.equal(cut.state.audio.edit.tracks.find((c) => c.id === cut.id).offsetMs, 2000);
  assert.equal(checkTimeline(cut.state), "");
  assert.throws(() => divideOrCopy(s, music, 0));
});

test("casting only invalidates inherited synthesized assets for the matching role", () => {
  const s = sample(),
    voice = s.audio.edit.tracks.find((c) => c.kind === "voice");
  voice.asset = "old";
  s.audio.edit.tracks.push({ ...voice, id: "line2", voice: "xiaoyi" }, { ...voice, id: "line3", name: "actor.wav" });
  const cast = changeVoiceDefault(s, "yunjian", "老范");
  assert.equal(cast.audio.characterVoices["老范"], "yunjian");
  assert.equal(cast.audio.edit.tracks.find((c) => c.id === voice.id).asset, undefined);
  assert.equal(cast.audio.edit.tracks.find((c) => c.id === "line2").asset, "old");
  assert.equal(cast.audio.edit.tracks.find((c) => c.id === "line3").asset, "old");
  assert.equal(voice.asset, "old");
});

test("tail cropping is explicit, bounds fades and leaves the undo state intact", () => {
  const s = sample();
  const voice = s.audio.edit.tracks.find((c) => c.kind === "voice");
  voice.fadeOutMs = 1000;
  voice.startMs = 45500;
  s.audio.edit.tracks.push({ ...voice, id: "past", startMs: 46000 });
  assert.match(checkTimeline(s), /超出/);
  const cropped = trimOverflow(s);
  assert.equal(checkTimeline(cropped), "");
  assert.equal(cropped.audio.edit.tracks.find((c) => c.id === voice.id).fadeOutMs, 500);
  assert.equal(
    cropped.audio.edit.tracks.some((c) => c.id === "past"),
    false,
  );
  assert.equal(voice.durationMs, 4000);
});
