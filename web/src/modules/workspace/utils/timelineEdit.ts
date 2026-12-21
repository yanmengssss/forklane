import type { Picture, Slice, Span, TimelineState } from "../types/timeline";
import { duration, newId, slices, effectiveVoice } from "./videoTimeline";

// Clamp bounds integer millisecond values to the valid interval.
export function clamp(n: number, min: number, max: number) {
  return Math.round(Math.max(min, Math.min(max, n)));
}

// WithTracks replaces the immutable list of independent clips.
export function withTracks(s: TimelineState, tracks: Span[]): TimelineState {
  return { ...s, audio: { ...s.audio, edit: { tracks } } };
}

// ChangeVoiceDefault invalidates only generated lines whose resolved voice changes.
export function changeVoiceDefault(state: TimelineState, next: string, actor?: string) {
  const audio = { ...state.audio };
  if (actor) {
    audio.characterVoices = { ...audio.characterVoices, [actor]: next };
    if (!next) delete audio.characterVoices[actor];
  } else audio.narratorVoice = next;
  const tracks = audio.edit.tracks.map((t) =>
    t.kind === "voice" && !t.name && effectiveVoice(t, audio) !== effectiveVoice(t, state.audio)
      ? { ...t, asset: undefined, offsetMs: 0 }
      : t,
  );
  return withTracks({ ...state, audio }, tracks);
}

// TrimOverflow explicitly crops or removes regions that no longer fit after picture edits.
export function trimOverflow(state: TimelineState) {
  const total = duration(state);
  return withTracks(
    state,
    state.audio.edit.tracks.flatMap((c) => {
      const remaining = total - c.startMs;
      if (remaining < 50) return [];
      if (remaining >= c.durationMs) return [c];
      return [
        {
          ...c,
          durationMs: remaining,
          fadeInMs: Math.min(remaining, c.fadeInMs || 0),
          fadeOutMs: Math.min(remaining, c.fadeOutMs || 0),
        },
      ];
    }),
  );
}

// PatchSpan bounds fades and discards stale synthesized assets after a speech change.
export function patchSpan(s: TimelineState, id: string, patch: Partial<Span>) {
  return withTracks(
    s,
    s.audio.edit.tracks.map((c) => {
      if (c.id !== id) return c;
      const next = { ...c, ...patch };
      if (
        c.kind === "voice" &&
        !c.name &&
        ["text", "speaker", "voice", "rate", "pitch", "emotion", "instruction"].some((k) => k in patch)
      ) {
        next.asset = undefined;
        next.offsetMs = 0;
      }
      next.durationMs = clamp(next.durationMs, 50, duration(s));
      next.startMs = clamp(next.startMs, 0, duration(s) - next.durationMs);
      next.fadeInMs = clamp(next.fadeInMs || 0, 0, next.durationMs);
      next.fadeOutMs = clamp(next.fadeOutMs || 0, 0, next.durationMs);
      return next;
    }),
  );
}

// WithFrames follows whole-node beds while leaving manually placed sections untouched.
export function withFrames(s: TimelineState, frames: Picture[]) {
  const total = duration({ ...s, frames });
  const tracks = s.audio.edit.tracks.map((c) =>
    (c.kind === "bgm" || c.kind === "ambience") && !c.startMs && c.durationMs === duration(s)
      ? { ...c, durationMs: total, fadeInMs: Math.min(total, c.fadeInMs || 0), fadeOutMs: Math.min(total, c.fadeOutMs || 0) }
      : c,
  );
  return withTracks({ ...s, frames }, tracks);
}

// PatchPicture changes visual parameters without altering the original source image.
export function patchPicture(s: TimelineState, id: string, patch: Partial<Picture>) {
  return withFrames(
    s,
    s.frames.map((f) => {
      if (f.clipId !== id) return f;
      const durationMs = clamp(patch.durationMs ?? f.durationMs, 100, 60000);
      return { ...f, ...patch, durationMs, durationSeconds: clamp(durationMs / 1000, 1, 10) };
    }),
  );
}

// Reorder moves one picture to an insertion index without shifting dialogue.
export function reorder(s: TimelineState, id: string, to: number) {
  const frames = s.frames.slice();
  const index = frames.findIndex((f) => f.clipId === id);
  if (index < 0) return s;
  frames.splice(clamp(to, 0, frames.length - 1), 0, ...frames.splice(index, 1));
  return { ...s, frames };
}

// RemoveSlice deletes one region only and preserves other tracks for precise edits.
export function removeSlice(s: TimelineState, item: Slice) {
  if (item.picture)
    return withFrames(
      s,
      s.frames.filter((f) => f.clipId !== item.id),
    );
  return withTracks(
    s,
    s.audio.edit.tracks.filter((c) => c.id !== item.id),
  );
}

// DivideOrCopy cuts at the playhead or duplicates a clip with a new independent identity.
export function divideOrCopy(s: TimelineState, item: Slice, at: number, copy = false) {
  const left = at - item.startMs,
    right = item.durationMs - left;
  const min = item.picture ? 100 : 50;
  if (!copy && (left < min || right < min)) throw new Error("请先把播放头移到选中片段内部");
  const id = newId();
  if (item.picture) {
    const f = item.picture;
    const frames = s.frames.slice();
    const index = frames.indexOf(f);
    const size = copy ? f.durationMs : right;
    frames.splice(index, 1, copy ? f : { ...f, durationMs: left, durationSeconds: clamp(left / 1000, 1, 10) }, {
      ...f,
      clipId: id,
      durationMs: size,
      durationSeconds: clamp(size / 1000, 1, 10),
    });
    return { state: withFrames(s, frames), id };
  }
  const c = item.span!;
  if (!copy && c.kind === "voice" && !c.asset) throw new Error("请先生成配音，再按音频位置分割");
  const next = {
    ...c,
    id,
    startMs: copy ? clamp(c.startMs + c.durationMs, 0, duration(s) - c.durationMs) : at,
    durationMs: copy ? c.durationMs : right,
    offsetMs: (c.offsetMs || 0) + (copy || c.kind === "subtitle" ? 0 : left),
  };
  let state = s;
  if (!copy) {
    state = patchSpan(s, c.id, { durationMs: left, fadeOutMs: 0 });
    next.fadeInMs = 0;
    next.fadeOutMs = Math.min(next.fadeOutMs || 0, right);
  }
  return { state: withTracks(state, [...state.audio.edit.tracks, next]), id };
}

// ResizeOrMove applies a drag relative to its initial state, keeping shared endpoints snapped.
export function resizeOrMove(
  s: TimelineState,
  item: Slice,
  mode: "left" | "right" | "move",
  delta: number,
  snap: number,
  playhead: number,
) {
  const all = slices(s);
  const end = item.startMs + item.durationMs;
  const edges = [
    0,
    playhead,
    duration(s),
    ...all.filter((c) => c.id !== item.id).flatMap((c) => [c.startMs, c.startMs + c.durationMs]),
  ];
  const origin = mode === "right" ? end : item.startMs;
  const adjustments = edges.flatMap((e) => (mode === "move" ? [e - end - delta, e - origin - delta] : [e - origin - delta]));
  const near = adjustments.sort((a, b) => Math.abs(a) - Math.abs(b))[0];
  if (Math.abs(near) <= snap) delta += near;
  if (item.picture) {
    if (mode === "move") {
      const target = all.filter((c) => c.picture).findIndex((c) => origin + delta < c.startMs + c.durationMs / 2);
      return reorder(s, item.id, target < 0 ? s.frames.length - 1 : target);
    }
    return patchPicture(s, item.id, { durationMs: item.durationMs + delta });
  }
  const c = item.span!;
  if (mode === "move") return patchSpan(s, item.id, { startMs: origin + delta });
  if (mode === "right")
    return patchSpan(s, item.id, { durationMs: clamp(item.durationMs + delta, 50, duration(s) - item.startMs) });
  const startMs = clamp(origin + delta, 0, end - 50);
  return patchSpan(s, item.id, {
    startMs,
    durationMs: end - startMs,
    offsetMs: Math.max(0, (c.offsetMs || 0) + startMs - origin),
  });
}
