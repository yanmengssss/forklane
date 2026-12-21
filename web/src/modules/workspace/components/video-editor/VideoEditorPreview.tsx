import { Pause, Play, RotateCcw, Volume2, VolumeX, ZoomIn, ZoomOut } from "lucide-react";
import { Button } from "../../../../components/ui/button";
import { mediaFileUrl } from "../../utils/taskPresentation";
import { clock, duration, slices } from "../../utils/videoTimeline";
import type { TimelineState } from "../../types/timeline";
import type { Playback } from "./useVideoEditorPlayback";

type Props = { projectId: string; state: TimelineState; player: Playback; px: number; zoom: (n: number) => void };

// VideoEditorPreview evaluates pictures and independent overlays against the common audio clock.
export function VideoEditorPreview({ projectId, state, player, px, zoom }: Props) {
  const total = duration(state);
  const time = Math.min(total - 1, player.time);
  const active = slices(state).filter((item) => time >= item.startMs && time < item.startMs + item.durationMs);
  const current = active.find((item) => item.picture);
  const frame = current?.picture;
  const progress = current ? (time - current.startMs) / current.durationMs : 0;
  const scale = 1 + (frame?.motion === "in" ? progress : frame?.motion === "out" ? 1 - progress : 0) * 0.12;
  const fade = Math.min(300, (frame?.durationMs || 1) / 3);
  const opacity =
    current && frame?.transition === "fade"
      ? Math.min(1, (time - current.startMs) / fade, (current.startMs + current.durationMs - time) / fade)
      : 1;

  return (
    <div className="edit-monitor">
      <div className="edit-preview">
        <div className="edit-stage">
          {frame && (
            <img
              alt={frame.shotId}
              src={mediaFileUrl(projectId, frame.imageJobId)}
              className="size-full object-contain"
              style={{ transform: "scale(" + scale + ")", opacity }}
            />
          )}
          {["top", "middle", "bottom"].map((pos) => (
            <div key={pos} className={"edit-captions " + pos}>
              {active
                .map((i) => i.span)
                .filter((c) => c?.kind === "subtitle" && !c.muted && (c.position || "bottom") === pos)
                .map((c) => (
                  <div
                    key={c!.id}
                    style={{
                      color: c!.color || "white",
                      fontSize: (c!.size || 38) / 12.8 + "cqw",
                      fontWeight: c!.font === "bold" ? 700 : 400,
                    }}
                  >
                    {c!.text}
                  </div>
                ))}
            </div>
          ))}
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-1 border-t border-white/10 px-2 py-2">
        <Button size="icon-sm" variant="ghost" title="回到开头" aria-label="回到开头" onClick={() => player.seek(0)}>
          <RotateCcw />
        </Button>
        <Button
          size="sm"
          aria-label={player.playing ? "暂停" : "播放预览"}
          onClick={player.toggle}
          className="bg-primary text-primary-foreground hover:bg-primary/90"
        >
          {player.playing ? <Pause /> : <Play />}
          {player.playing ? "暂停" : "播放"}
        </Button>
        <Button size="icon-sm" variant="ghost" aria-label="切换预览静音" onClick={player.mute}>
          {player.muted ? <VolumeX /> : <Volume2 />}
        </Button>
        <span className="mr-auto font-mono text-xs">
          {clock(player.time)} <span className="text-slate-400">/ {clock(total)}</span>
        </span>
        <div className="flex items-center gap-1">
          <Button size="icon-sm" variant="ghost" aria-label="缩小时间轴" onClick={() => zoom(Math.max(10, px - 10))}>
            <ZoomOut />
          </Button>
          <span className="text-xs text-slate-400">{px}px/s</span>
          <Button size="icon-sm" variant="ghost" aria-label="放大时间轴" onClick={() => zoom(Math.min(240, px + 10))}>
            <ZoomIn />
          </Button>
        </div>
      </div>
    </div>
  );
}
