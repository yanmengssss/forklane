import { loadCharacterVoices } from "../enum/audio";
import type { NodeMedia } from "./projectMedia";
import type { Picture, Slice, Span, TimelineState, SoundKind } from "../types/timeline";
import { MAX_SHOTS, MAX_TIMELINE_MS } from "../enum/timeline";

// NewId keeps two copies of one source independently selectable.
export function newId() {
  return crypto.randomUUID();
}

// Duration returns the authoritative end of the picture sequence in milliseconds.
export function duration(state: TimelineState) {
  return state.frames.reduce((sum, f) => sum + f.durationMs, 0);
}

// Slices derives picture positions without changing the independent track clocks.
export function slices(state: TimelineState): Slice[] {
  let cursor = 0;
  const items: Slice[] = state.frames.map((picture) => {
    const startMs = cursor;
    cursor += picture.durationMs;
    return { id: picture.clipId, kind: "video", startMs, durationMs: picture.durationMs, picture };
  });
  return items.concat(state.audio.edit.tracks.map((span) => ({ ...span, span })));
}

// Clock formats exact millisecond positions on the transport.
export function clock(ms: number) {
  const time = Math.max(0, Math.round(ms));
  return (
    [Math.floor(time / 60000), Math.floor(time / 1000) % 60].map((n) => String(n).padStart(2, "0")).join(":") +
    "." +
    String(time % 1000).padStart(3, "0")
  );
}

// NewSpan initializes a freestanding caption or audio region.
export function newSpan(kind: SoundKind, startMs: number, durationMs: number): Span {
  const preset = kind === "bgm" ? "calm" : kind === "ambience" || kind === "effect" ? "rain" : undefined;
  return { id: newId(), kind, startMs, durationMs, volume: kind === "bgm" ? 28 : kind === "ambience" ? 22 : 100, preset };
}

// EffectiveVoice resolves explicit, cast and narrator choices in order.
export function effectiveVoice(s: Span, audio: TimelineState["audio"]) {
  return (
    s.voice ||
    (s.speaker && Object.hasOwn(audio.characterVoices, s.speaker) && audio.characterVoices[s.speaker]) ||
    audio.narratorVoice
  );
}

// RecognizeLine matches dialogue fragments against named script lines while ignoring punctuation.
function recognizeLine(text: string, lines: string[]) {
  const clean = text.replace(/[\s\p{P}]/gu, "");
  if (!clean) return;
  const matches = lines
    .map((line) => line.trim().match(/^([^：:\s]{1,12})[：:\s]+(.+)$/u))
    .filter((row) => row && !row[1].startsWith("△") && row[2].replace(/[\s\p{P}]/gu, "").includes(clean));
  return matches.length === 1 ? matches[0] : undefined;
}

// InitialTimeline restores exact edited media or builds a fresh editable assembly from all storyboard images.
export function initialTimeline(
  projectId: string,
  nodeId: string,
  media: NodeMedia,
  lines: string[],
  defaultVoice = "yunxi",
): TimelineState {
  const previous = media.videoAudio;
  const characterVoices = { ...previous?.characterVoices, ...loadCharacterVoices(projectId) };
  if (previous?.edit && media.videoFrames?.length) {
    return {
      frames: media.videoFrames as Picture[],
      audio: {
        narratorVoice: previous.narratorVoice || "yunxi",
        characterVoices,
        edit: { tracks: previous.edit.tracks || [] },
      },
    };
  }
  const old = new Map(media.videoFrames?.map((f) => [f.imageJobId, f]));
  let legacy: Partial<TimelineState["audio"]> & { mood?: string; ambience?: string } = previous || {};
  try {
    const draft = JSON.parse(localStorage.getItem("forklane:video-timeline:" + projectId + ":" + nodeId) || "null");
    if (draft?.clips?.some((f: Picture) => media.shots.some((s) => s.id === f.imageJobId))) {
      for (const f of draft.clips) old.set(f.imageJobId, f);
      legacy = { ...legacy, ...draft.audio };
    }
  } catch {
    /* Missing legacy drafts do not block loading media. */
  }
  const frames: Picture[] = [],
    tracks: Span[] = [];
  let time = 0,
    lastLine = "",
    lastVoice: Span | undefined;
  for (const shot of media.shots) {
    const f = old.get(shot.id);
    const durationSeconds = Math.min(10, Math.max(1, f?.durationSeconds || shot.durationSeconds || 4));
    const ms = durationSeconds * 1000;
    frames.push({ imageJobId: shot.id, shotId: shot.shotId, clipId: newId(), durationMs: ms, durationSeconds });
    const text = (f?.subtitle ?? shot.subtitle ?? "").trim();
    const prefix = text.match(/^([^：:\s]{1,12})[：:]\s*(.+)$/);
    const spoken = prefix?.[2] || text;
    const row = recognizeLine(spoken, lines);
    const speaker = f?.speaker || prefix?.[1] || row?.[1] || "";
    const authored = !!(
      f?.voice ||
      f?.speaker ||
      f?.pauseAfterMs ||
      (f?.rate && f.rate !== "+0%") ||
      (f?.pitch && f.pitch !== "+0Hz") ||
      (f?.subtitle !== undefined && f.subtitle !== shot.subtitle)
    );
    if (text) {
      tracks.push({ ...newSpan("subtitle", time, ms), text, muted: f?.hideSubtitle });
      if (!authored && lastLine && row?.[0] === lastLine && lastVoice && lastVoice.speaker === speaker) {
        lastVoice.durationMs += ms;
        const merged = (lastVoice.text + "，" + spoken).replace(/([，。！？])，/g, "$1");
        lastVoice.text = row[2].replace(/[\s\p{P}]/gu, "") === merged.replace(/[\s\p{P}]/gu, "") ? row[2] : merged;
      } else {
        lastVoice = {
          ...newSpan("voice", time, Math.max(50, ms - (f?.pauseAfterMs || 0))),
          speaker,
          text: spoken,
          voice: f?.voice,
          rate: f?.rate,
          pitch: f?.pitch,
          volume: f?.volume || 100,
        };
        tracks.push(lastVoice);
      }
    }
    lastLine = text && !authored ? row?.[0] || "" : "";
    time += ms;
  }
  const mix = { ...previous, ...legacy };
  if (mix.mood !== "none")
    tracks.push({ ...newSpan("bgm", 0, time), preset: mix.mood || "calm", volume: mix.bgmVolume ?? 28, muted: mix.bgmMuted });
  if (mix.ambience && mix.ambience !== "none")
    tracks.push({
      ...newSpan("ambience", 0, time),
      preset: mix.ambience,
      volume: mix.ambienceVolume ?? 22,
      muted: mix.ambienceMuted,
    });
  return { frames, audio: { characterVoices, narratorVoice: legacy.narratorVoice || defaultVoice, edit: { tracks } } };
}

// CheckTimeline reports invalid geometry without silently dropping or trimming any media.
export function checkTimeline(state: TimelineState) {
  const total = duration(state);
  if (!state.frames.length || state.frames.length > MAX_SHOTS) return "请保留 1 至 64 个画面";
  if (total > MAX_TIMELINE_MS) return "单个节点的画面不能超过 10 分钟";
  if (state.audio.edit.tracks.length > 256) return "独立片段不能超过 256 个";
  if (state.audio.edit.tracks.some((s) => s.startMs < 0 || s.startMs + s.durationMs > total))
    return "有片段超出画面，请先缩短片段或延长画面";
  if (state.audio.edit.tracks.some((s) => (s.text?.length || 0) > 200)) return "单段台词或字幕最多 200 字";
  return "";
}
