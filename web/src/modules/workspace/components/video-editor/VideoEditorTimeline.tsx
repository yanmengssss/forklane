import { useEffect, useRef, type PointerEvent } from "react";
import { Plus, Film, Mic, Music, Captions, Waves, AudioLines } from "lucide-react";
import { Button } from "../../../../components/ui/button";
import { TRACKS, TRACK_KINDS, type TrackKind } from "../../enum/timeline";
import { BGM_MOOD_OPTIONS, AMBIENCE_OPTIONS } from "../../enum/audio";
import type { Slice, TimelineState } from "../../types/timeline";
import { duration, slices, clock } from "../../utils/videoTimeline";
import { resizeOrMove } from "../../utils/timelineEdit";
import { mediaFileUrl } from "../../utils/taskPresentation";
import { audioUrl } from "../../api/audioPreview";
import type { Playback } from "./useVideoEditorPlayback";

const icons = { video: Film, voice: Mic, subtitle: Captions, bgm: Music, ambience: Waves, effect: AudioLines };
type Props = {
  locked: boolean;
  projectId: string;
  state: TimelineState;
  selected: string;
  select: (id: string) => void;
  px: number;
  player: Playback;
  snap: boolean;
  add: (kind: TrackKind) => void;
  apply: (s: TimelineState) => void;
  preview: (s?: TimelineState) => void;
};

// Rows allocates extra lanes for overlapping spans so each remains selectable.
function rows(items: Slice[]) {
  const lanes: Slice[][] = [[]];
  for (const item of items.sort((a, b) => a.startMs - b.startMs)) {
    const free = lanes.find((row) => !row.length || row.at(-1)!.startMs + row.at(-1)!.durationMs <= item.startMs);
    if (free) free.push(item);
    else lanes.push([item]);
  }
  return lanes;
}

// ClipLabel describes the recorded material, keeping pending TTS visible.
function clipLabel(item: Slice) {
  const c = item.span;
  if (!c) return item.picture!.shotId;
  if (c.name) return c.name;
  if (c.kind === "subtitle") return c.text || "新字幕";
  if (c.kind === "voice") return (c.speaker || "旁白") + (c.asset ? " · " : " · 待生成 · ") + (c.text || "新台词");
  return [...BGM_MOOD_OPTIONS, ...AMBIENCE_OPTIONS].find((o) => o.value === c.preset)?.label || "音频";
}

// VisiblePeaks aligns the waveform with source trims, silence and looping beds.
function visiblePeaks(c: NonNullable<Slice["span"]>, sample: { duration: number; peaks: number[] }) {
  const loop = c.kind === "bgm" || c.kind === "ambience";
  return sample.peaks.map((_, i) => {
    const at = (c.offsetMs || 0) + (i * c.durationMs) / sample.peaks.length;
    return sample.peaks[Math.floor(((loop ? at % sample.duration : at) * sample.peaks.length) / sample.duration)] || 0;
  });
}

// VideoEditorTimeline supports snapping, edge trimming, picture reordering and ruler seeking.
export function VideoEditorTimeline({
  locked,
  projectId,
  state,
  selected,
  select,
  px,
  player,
  snap,
  add,
  apply,
  preview,
}: Props) {
  const scroll = useRef<HTMLDivElement>(null);
  const all = slices(state);
  const end = Math.max(duration(state), ...all.map((i) => i.startMs + i.durationMs));
  const left = 88,
    scale = px / 1000;
  const step = px >= 80 ? 1 : px >= 36 ? 2 : 5;
  const cleanup = useRef<() => void>(() => {});
  useEffect(() => () => cleanup.current(), []);
  useEffect(() => {
    const el = scroll.current;
    if (!el || !player.playing) return;
    const x = player.time * scale;
    if (x < el.scrollLeft || x > el.scrollLeft + el.clientWidth - left - 24) el.scrollLeft = Math.max(0, x - 40);
  }, [player.time, player.playing, scale]);

  // Reveal a selected clip when switching roles or navigating with the keyboard.
  useEffect(() => {
    const el = scroll.current;
    const active = el?.querySelector('[data-active="true"]');
    if (!el || !(active instanceof HTMLElement)) return;
    if (active.offsetLeft + active.offsetWidth < el.scrollLeft || active.offsetLeft > el.scrollLeft + el.clientWidth - left) {
      el.scrollLeft = Math.max(0, active.offsetLeft - 20);
    }
  }, [selected]);

  // Gesture computes every drag preview from the original snapshot and commits only on release.
  function gesture(e: PointerEvent, item?: Slice, mode: "left" | "right" | "move" = "move") {
    if (e.button !== 0 || player.busy) return;
    e.preventDefault();
    e.stopPropagation();
    const el = scroll.current!;
    const x = e.clientX,
      offset = el.scrollLeft;
    let next: TimelineState | undefined;
    if (item) {
      select(item.id);
      player.stop();
    }
    // Move snaps to nearby edges unless Alt is held.
    function move(event: { clientX: number; altKey: boolean }) {
      const rect = el.getBoundingClientRect();
      if (!item) {
        player.seek(Math.round((event.clientX - rect.left + el.scrollLeft - left) / scale));
        return;
      }
      if (Math.abs(event.clientX - x) < 3 && !next) return;
      if (event.clientX > rect.right - 24) el.scrollLeft += 12;
      if (event.clientX < rect.left + left + 16) el.scrollLeft -= 12;
      next = resizeOrMove(
        state,
        item,
        mode,
        (event.clientX - x + el.scrollLeft - offset) / scale,
        snap && !event.altKey ? 6 / scale : 0,
        player.time,
      );
      preview(next);
    }
    // Detach releases the global listeners even when the editor is dismissed mid-drag.
    function detach() {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", finish);
      window.removeEventListener("pointercancel", cancel);
      window.removeEventListener("blur", cancel);
    }
    // Finish commits one operation or navigates to the selected clip on click.
    function finish() {
      detach();
      if (next) apply(next);
      else if (item) player.seek(item.startMs);
    }
    // Cancel abandons an interrupted gesture.
    function cancel() {
      detach();
      preview();
    }
    cleanup.current = detach;
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", finish);
    window.addEventListener("pointercancel", cancel);
    window.addEventListener("blur", cancel);
    if (!item) move(e);
  }

  return (
    <div inert={locked} ref={scroll} className="edit-tracks" aria-label="多轨视频时间轴">
      <div className="relative" style={{ width: left + end * scale + 80, minWidth: "100%" }}>
        <div
          className="pointer-events-none absolute inset-y-0 z-20 w-[2px] bg-[#e1dbff]"
          style={{ left: left + player.time * scale }}
        >
          <i className="absolute -left-1 top-0 h-3 w-2.5 rounded-b-sm bg-white" />
        </div>
        <div className="sticky top-0 z-10 flex h-7 cursor-crosshair touch-none bg-[#12192a]" onPointerDown={(e) => gesture(e)}>
          <div className="edit-track-title">时间轴</div>
          {Array.from({ length: Math.ceil(end / 1000 / step) + 1 }, (_, i) => (
            <span
              key={i}
              className="absolute bottom-0 border-l border-white/20 pl-1 font-mono text-[10px] text-slate-400"
              style={{ left: left + i * step * px }}
            >
              {i * step}s
            </span>
          ))}
        </div>
        {TRACK_KINDS.map((kind) => {
          const Icon = icons[kind];
          const { color, label } = TRACKS[kind];
          const height = kind === "video" ? 54 : 37;
          return (
            <div key={kind} className="flex border-t border-white/8">
              <div className="edit-track-title" style={{ color }}>
                <Icon size={14} />
                {label}
                <Button
                  variant="ghost"
                  size="icon-xs"
                  title={"添加" + label}
                  aria-label={"添加" + label}
                  onClick={() => add(kind)}
                >
                  <Plus />
                </Button>
              </div>
              <div className="flex-1">
                {rows(all.filter((item) => item.kind === kind)).map((lane, index) => (
                  <div key={index} style={{ height }} className="relative">
                    {lane.map((item) => {
                      const c = item.span;
                      const sample = c && player.samples[audioUrl(c)];
                      const title = clipLabel(item);
                      return (
                        <div
                          key={item.id}
                          className="edit-region"
                          data-active={selected === item.id}
                          data-muted={!!c?.muted}
                          style={{ left: item.startMs * scale, width: Math.max(4, item.durationMs * scale - 2), color }}
                        >
                          <Button
                            variant="ghost"
                            aria-pressed={item.id === selected}
                            aria-label={label + " " + title}
                            title={title + " · " + clock(item.durationMs)}
                            onPointerDown={(e) => gesture(e, item)}
                            onClick={(e) => {
                              if (!e.detail) {
                                select(item.id);
                                player.seek(item.startMs);
                              }
                            }}
                          >
                            {item.picture && (
                              <img
                                draggable={false}
                                alt=""
                                src={mediaFileUrl(projectId, item.picture.imageJobId)}
                                className="h-full w-14 shrink-0 object-cover"
                              />
                            )}
                            {sample && (
                              <svg
                                className="pointer-events-none absolute inset-0 size-full! opacity-40"
                                preserveAspectRatio="none"
                                viewBox={"0 0 120 40"}
                                aria-hidden
                              >
                                {visiblePeaks(c, sample).map((y, i) => (
                                  <path
                                    key={i}
                                    stroke="currentColor"
                                    strokeWidth=".8"
                                    d={"M" + i + " " + (20 - 19 * y) + " v" + 38 * y}
                                  />
                                ))}
                              </svg>
                            )}
                            <span className="relative truncate px-1">
                              {title}
                              {item.picture && <small className="block text-left">{item.durationMs / 1000}s</small>}
                            </span>
                          </Button>
                          {c && (
                            <span
                              className="edit-grip left-0"
                              title="裁剪起点"
                              onPointerDown={(e) => gesture(e, item, "left")}
                            />
                          )}
                          <span
                            className="edit-grip right-0"
                            title="调整结束时间"
                            onPointerDown={(e) => gesture(e, item, "right")}
                          />
                        </div>
                      );
                    })}
                  </div>
                ))}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
