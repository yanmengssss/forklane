import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { message } from "../../../../components/message";
import { errorMessage } from "../../../../utils/request";
import { audioBytes, audioUrl, fetchTtsPreview, uploadAudio } from "../../api/audioPreview";
import type { Span, TimelineState } from "../../types/timeline";
import { effectiveVoice, duration } from "../../utils/videoTimeline";
import { withTracks } from "../../utils/timelineEdit";

type Sample = { duration: number; peaks: number[] };

// SampleInfo derives a compact waveform directly from decoded samples.
function sampleInfo(buffer: AudioBuffer) {
  const samples = buffer.getChannelData(0);
  const peaks = Array.from({ length: 120 }, (_, i) => {
    let peak = 0;
    for (let j = Math.floor((i * samples.length) / 120); j < ((i + 1) * samples.length) / 120; j += 4)
      peak = Math.max(peak, Math.abs(samples[j] || 0));
    return peak;
  });
  return { duration: Math.round(buffer.duration * 1000), peaks };
}

// UseVideoEditorPlayback controls one sample clock for uploaded sounds, generated lines and background beds.
export function useVideoEditorPlayback(state: TimelineState, apply: (next: TimelineState) => void) {
  const [time, setTime] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [muted, setMuted] = useState(false);
  const [busy, setBusy] = useState("");
  const [samples, setSamples] = useState<Record<string, Sample>>({});
  const context = useRef<AudioContext | null>(null);
  const buffers = useRef(new Map<string, Promise<AudioBuffer>>());
  const epoch = useRef(0);
  const synthesis = useRef<AbortController | null>(null);
  const raf = useRef(0);
  const sources = useRef<AudioBufferSourceNode[]>([]);
  const total = duration(state);

  // Stop cancels scheduled and in-flight playback without deleting generated clips.
  function stop() {
    epoch.current++;
    cancelAnimationFrame(raf.current);
    for (const source of sources.current) source.stop();
    sources.current = [];
    setPlaying(false);
  }
  useEffect(
    () => () => {
      stop();
      synthesis.current?.abort();
      void context.current?.close();
      context.current = null;
    },
    [],
  );
  useLayoutEffect(() => {
    stop();
    setTime((t) => Math.min(t, total));
  }, [state]);

  // AudioContextForGesture unlocks Web Audio from a user interaction.
  function audioContextForGesture() {
    const ctx = (context.current ??= new AudioContext());
    if (ctx.state === "suspended") void ctx.resume();
    return ctx;
  }

  // Decode caches each distinct audio object and shares it between duplicate clips.
  async function decode(c: Span, blob?: Blob) {
    const key = audioUrl(c);
    let promise = buffers.current.get(key);
    if (!promise) {
      const ctx = audioContextForGesture();
      promise = (blob ? blob.arrayBuffer() : audioBytes(c)).then((data) => ctx.decodeAudioData(data));
      buffers.current.set(key, promise);
      try {
        const buffer = await promise;
        setSamples((prev) => ({ ...prev, [key]: sampleInfo(buffer) }));
      } catch (err) {
        buffers.current.delete(key);
        throw err;
      }
    }
    return promise;
  }

  // Generate binds the exact preview asset to its timeline region.
  async function generate(c: Span, signal: AbortSignal) {
    const voice = effectiveVoice(c, state.audio);
    const { asset, blob } = await fetchTtsPreview({ ...c, voice }, signal);
    signal.throwIfAborted();
    const next = { ...c, asset, offsetMs: 0 };
    const buffer = await decode(next, blob);
    const ms = Math.round(buffer.duration * 1000);
    if (ms > total - c.startMs) message.warning("配音超出片尾，请延长画面或裁掉超出的部分");
    else if (ms > c.durationMs + 50) message.warning("配音比原选区长，已延长片段，请检查与下一句的重叠");
    return { ...next, durationMs: Math.max(c.durationMs, ms) };
  }

  // Schedule decodes offsets, looping, clip boundaries and fade envelopes consistently with the renderer.
  function schedule(c: Span, buffer: AudioBuffer, origin: number, when: number, solo = false) {
    const ctx = audioContextForGesture();
    const source = ctx.createBufferSource();
    source.buffer = buffer;
    source.loop = !solo && (c.kind === "bgm" || c.kind === "ambience");
    const gain = ctx.createGain();
    const elapsed = solo ? 0 : Math.max(0, origin - c.startMs);
    const start = when + (solo ? 0 : Math.max(0, c.startMs - origin) / 1000);
    const len = solo ? buffer.duration : (c.durationMs - elapsed) / 1000;
    const offset = solo ? 0 : ((c.offsetMs || 0) + elapsed) / 1000;
    if (len <= 0 || (!source.loop && offset >= buffer.duration)) return;
    const vol = solo ? 1 : muted ? 0 : c.volume / 100;
    const fadeIn = solo ? 0 : c.fadeInMs || 0,
      fadeOut = solo ? 0 : c.fadeOutMs || 0;
    const curve = new Float32Array(128);
    for (let i = 0; i < curve.length; i++) {
      const ms = (i * len * 1000) / (curve.length - 1);
      curve[i] =
        vol * (fadeIn ? Math.min(1, (elapsed + ms) / fadeIn) : 1) * (fadeOut ? Math.min(1, (len * 1000 - ms) / fadeOut) : 1);
    }
    gain.gain.setValueCurveAtTime(curve, start, len);
    source.connect(gain).connect(ctx.destination);
    source.start(start, source.loop ? offset % buffer.duration : offset, len);
    sources.current.push(source);
  }

  // Play starts all prepared clips together from the current playhead.
  async function play(origin = time) {
    stop();
    const token = epoch.current;
    const ctx = audioContextForGesture();
    if (origin >= total) origin = 0;
    const tracks = state.audio.edit.tracks.filter(
      (c) => !c.muted && c.kind !== "subtitle" && c.startMs + c.durationMs > origin,
    );
    if (!muted && tracks.some((c) => c.kind === "voice" && c.text && !c.asset))
      message.info("未生成的人声将跳过，点「生成配音」后可听完整混音");
    setPlaying(true);
    try {
      const ready = await Promise.all(
        (muted ? [] : tracks.filter(audioUrl)).map(async (c) => ({ c, buffer: await decode(c) })),
      );
      if (token !== epoch.current) return;
      const start = ctx.currentTime + 0.035;
      for (const item of ready) schedule(item.c, item.buffer, origin, start);
      // Tick tracks actual output time rather than animation frame intervals.
      function tick() {
        if (token !== epoch.current) return;
        const now = origin + Math.max(0, Math.round((ctx.currentTime - start) * 1000));
        if (now >= total) {
          stop();
          setTime(total);
          return;
        }
        setTime(now);
        raf.current = requestAnimationFrame(tick);
      }
      tick();
    } catch {
      if (token === epoch.current) {
        stop();
        message.error("音轨加载失败，请检查音频素材或网络");
      }
    }
  }

  // Prepare synthesizes missing lines or auditions a single existing source.
  async function prepare(target?: Span, regenerate = false) {
    if (busy) return;
    stop();
    const ctx = audioContextForGesture();
    const tracks = state.audio.edit.tracks.slice();
    const controller = new AbortController();
    synthesis.current = controller;
    const signal = controller.signal;
    setBusy("准备音频");
    let changed = false;
    try {
      const list = target ? [target] : tracks.filter((c) => !c.muted && c.kind === "voice" && !c.asset && c.text?.trim());
      if (!list.length) message.info("所有有效人声均已准备");
      for (const [index, c] of list.entries()) {
        if (ctx.state === "closed" || signal.aborted) break;
        setBusy("处理中 " + (index + 1) + "/" + list.length);
        let next = c;
        if (c.kind === "voice" && (!c.asset || regenerate)) {
          next = await generate(c, signal);
          signal.throwIfAborted();
          tracks[tracks.indexOf(c)] = next;
          changed = true;
        }
        if (target) {
          const buffer = await decode(next);
          if (changed) {
            apply(withTracks(state, tracks));
            changed = false;
          }
          requestAnimationFrame(() => {
            if (context.current === ctx && ctx.state !== "closed") schedule(next, buffer, 0, ctx.currentTime, true);
          });
        }
      }
    } catch (e) {
      if (signal.aborted) message.info("已停止生成，完成的配音会保留");
      else message.error(errorMessage(e));
    } finally {
      synthesis.current = null;
      if (changed) apply(withTracks(state, tracks));
      setBusy("");
    }
  }

  // ImportSound validates a local recording before uploading it for durable rendering.
  async function importSound(c: Span, file: File) {
    if (file.size > 32 * 1024 * 1024) {
      message.error("音频文件最多 32 MiB");
      return;
    }
    stop();
    setBusy("上传音频");
    try {
      const ctx = audioContextForGesture();
      const buffer = await ctx.decodeAudioData(await file.arrayBuffer());
      const { asset } = await uploadAudio(file);
      const clip = {
        ...c,
        asset,
        name: file.name,
        preset: undefined,
        offsetMs: 0,
        durationMs: Math.min(total - c.startMs, Math.max(50, Math.round(buffer.duration * 1000))),
        fadeInMs: 0,
        fadeOutMs: 0,
      };
      buffers.current.set(audioUrl(clip), Promise.resolve(buffer));
      setSamples((prev) => ({ ...prev, [audioUrl(clip)]: sampleInfo(buffer) }));
      apply(
        withTracks(
          state,
          state.audio.edit.tracks.map((x) => (x.id === c.id ? clip : x)),
        ),
      );
    } catch (e) {
      message.error(errorMessage(e));
    } finally {
      setBusy("");
    }
  }

  // Seek pauses the current mix and positions the visual playhead.
  function seek(ms: number) {
    stop();
    setTime(Math.max(0, Math.min(total, ms)));
  }
  return {
    time,
    playing,
    busy,
    muted,
    samples,
    prepare,
    cancel: synthesis.current ? () => synthesis.current?.abort() : undefined,
    seek,
    importSound,
    stop,
    toggle: () => (playing ? stop() : void play()),
    mute: () => {
      stop();
      setMuted(!muted);
    },
  };
}
export type Playback = ReturnType<typeof useVideoEditorPlayback>;
