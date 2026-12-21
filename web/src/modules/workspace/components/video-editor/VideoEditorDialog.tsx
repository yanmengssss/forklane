import { useMemo, useState } from "react";
import { Check, Film, Mic, X, AudioLines, Clapperboard } from "lucide-react";
import { Dialog, DialogContent, DialogTitle, DialogDescription } from "../../../../components/ui/dialog";
import { Button } from "../../../../components/ui/button";
import { message } from "../../../../components/message";
import { errorMessage } from "../../../../utils/request";
import { renderNodeVideo } from "../../api/media";
import type { listVoices } from "../../api/audioPreview";
import { readVoiceLibrary, withSavedVoices, preferredVoice, mergeVoices } from "../../utils/cosyVoice";
import { VOICE_OPTIONS } from "../../enum/audio";
import { type TrackKind } from "../../enum/timeline";
import type { NodeMedia } from "../../utils/projectMedia";
import type { Option, Scope } from "../../types/timeline";
import { checkTimeline, duration, initialTimeline, newId, newSpan, slices } from "../../utils/videoTimeline";
import { clamp, divideOrCopy, removeSlice, withFrames, withTracks } from "../../utils/timelineEdit";
import { useEditSession } from "./useEditSession";
import { useVideoEditorPlayback } from "./useVideoEditorPlayback";
import { VideoEditorPreview } from "./VideoEditorPreview";
import { VideoEditorTimeline } from "./VideoEditorTimeline";
import { VideoEditorInspector } from "./VideoEditorInspector";
import { EditTools } from "./EditTools";
import { VoiceCast } from "./VoiceCast";
import "./editor.css";

type Props = Scope & {
  catalogue: Awaited<ReturnType<typeof listVoices>>;
  onClose: () => void;
  sceneTitle: string;
  lines: string[];
  media: NodeMedia;
};

// VideoEditorDialog keeps editor identity stable across media and creative-document refreshes.
export function VideoEditorDialog(props: Props) {
  const { projectId, revisionId, nodeId, onClose, media, lines, sceneTitle } = props;
  const { configured, items } = props.catalogue;
  const [initial] = useState(() => initialTimeline(projectId, nodeId, media, lines, preferredVoice(items)));
  const session = useEditSession({ projectId, revisionId, nodeId }, initial);
  const { state, apply } = session;
  const player = useVideoEditorPlayback(state, apply);
  const [id, setId] = useState("");
  const [cast, showCast] = useState(false);
  // Select returns from the voice settings to the chosen clip.
  function select(id: string) {
    setId(id);
    showCast(false);
  }
  const [snap, setSnap] = useState(true);
  const [px, zoom] = useState(60);
  const [exporting, setExporting] = useState(false);
  const [designing, setDesigning] = useState(false);
  const [options, setVoices] = useState<Option[]>(() =>
    mergeVoices(
      readVoiceLibrary(projectId),
      items,
      VOICE_OPTIONS.map((o) => ({ ...o, label: "Edge · " + o.label })),
    ),
  );
  const voices = useMemo(() => withSavedVoices(options, state.audio), [options, state.audio]);
  const all = useMemo(() => slices(state), [state]);
  const selected = all.find((i) => i.id === id) || all[0];
  const total = duration(state);
  const problem = checkTimeline(state);
  const locked = designing || !!player.busy || exporting || !session.ready;
  const missing = state.audio.edit.tracks.filter((c) => c.kind === "voice" && c.text?.trim() && !c.asset && !c.muted).length;

  // Close flushes pending edits and never implicitly publishes a render.
  async function close() {
    if (locked && session.ready) return;
    player.stop();
    if (session.ready) await session.save();
    onClose();
  }

  // Add creates a region on the target lane at the current playhead.
  function add(kind: TrackKind) {
    if (kind === "video") {
      const frames = state.frames.slice();
      const here =
        selected.picture || all.find((i) => i.picture && i.startMs + i.durationMs > player.time)?.picture || frames.at(-1)!;
      const frame = { ...here, clipId: newId() };
      frames.splice(frames.indexOf(here) + 1, 0, frame);
      apply(withFrames(state, frames));
      select(frame.clipId);
    } else {
      const start = clamp(player.time, 0, total - 50);
      const c = newSpan(kind, start, Math.min(total - start, kind === "bgm" || kind === "ambience" ? total : 2000));
      apply(withTracks(state, [...state.audio.edit.tracks, c]));
      select(c.id);
    }
  }

  // CutOrCopy preserves the independent time of unrelated tracks.
  function cutOrCopy(copy: boolean) {
    try {
      const result = divideOrCopy(state, selected, player.time, copy);
      apply(result.state);
      select(result.id);
    } catch (error) {
      message.warning(errorMessage(error));
    }
  }

  // Remove guards the last visible picture before removing a single region.
  function remove() {
    if (selected.picture && state.frames.length === 1) {
      message.warning("至少保留一个画面");
      return;
    }
    const next = removeSlice(state, selected);
    apply(next);
    select(slices(next).find((i) => i.kind === selected.kind)?.id || "");
  }

  // Publish stores the exact timeline before dispatching its immutable rendering job.
  async function publish() {
    if (problem || locked || missing) return;
    player.stop();
    setExporting(true);
    try {
      if (!(await session.save(true))) throw new Error("工程尚未同步，无法导出");
      await renderNodeVideo(projectId, revisionId, nodeId, media.shots, newId(), state.audio, state.frames);
      message.success("已提交完整时间轴，可在任务中心查看合成进度");
      onClose();
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setExporting(false);
    }
  }

  // Shortcuts leave form editing and native text undo untouched.
  function shortcuts(e: React.KeyboardEvent) {
    if (
      locked ||
      e.target instanceof HTMLInputElement ||
      e.target instanceof HTMLTextAreaElement ||
      (e.target instanceof HTMLElement && e.target.closest('[role="combobox"],[role="listbox"]'))
    )
      return;
    const key = e.key.toLowerCase(),
      ctrl = e.metaKey || e.ctrlKey;
    if (cast && !ctrl) return;
    if (ctrl && key === "z") session.travel(!e.shiftKey);
    else if (ctrl && key === "y") session.travel(false);
    else if (ctrl && key === "d") cutOrCopy(true);
    else if (ctrl && key === "s") void session.save();
    else if (key === "delete") remove();
    else if (key === "s" && !ctrl) cutOrCopy(false);
    else if (key === " " && !(e.target instanceof HTMLButtonElement)) player.toggle();
    else return;
    e.preventDefault();
    e.stopPropagation();
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) void close();
      }}
    >
      <DialogContent
        showCloseButton={false}
        className="edit-dialog dark"
        onKeyDown={shortcuts}
        onPointerDownOutside={(e) => e.preventDefault()}
      >
        <header className="edit-header">
          <div className="flex min-w-0 items-center gap-2">
            <Clapperboard className="shrink-0 text-primary" size={21} />
            <div className="min-w-0">
              <DialogTitle className="truncate text-base">剪辑台 · {sceneTitle}</DialogTitle>
              <DialogDescription className="truncate text-xs text-slate-400">
                {state.frames.length} 个画面 · {session.status}
                {!session.saved && !media.videoAudio?.edit && media.videoUrl ? " · 分镜重建，未载入原片混音" : ""}
              </DialogDescription>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              size="sm"
              variant={cast ? "default" : "secondary"}
              aria-pressed={cast}
              disabled={locked}
              onClick={() => showCast(!cast)}
            >
              <AudioLines /> TTS 音色
            </Button>
            <Button
              size="sm"
              variant="ghost"
              title="保存工程 Ctrl+S"
              onClick={() =>
                void session
                  .save(true)
                  .then((ok) => (ok ? message.success("工程已保存") : message.warning(problem || "未能同步")))
              }
              disabled={locked || !!problem}
            >
              <Check />
              保存
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={!player.cancel && (locked || !missing)}
              onClick={() => (player.cancel ? player.cancel() : void player.prepare())}
            >
              <Mic />
              {designing
                ? "设计音色中"
                : player.cancel
                  ? "停止 · " + player.busy
                  : player.busy || "生成配音 " + (missing || "")}
            </Button>
            <Button
              size="sm"
              className="bg-primary text-primary-foreground hover:bg-primary/90"
              disabled={locked || !!problem || missing > 0}
              title={problem || (missing ? "先生成未准备的人声" : "导出整个节点")}
              onClick={() => void publish()}
            >
              <Film />
              {exporting ? "提交中" : "导出视频"}
            </Button>
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label="关闭剪辑台"
              disabled={locked && session.ready}
              onClick={() => void close()}
            >
              <X />
            </Button>
          </div>
        </header>
        <div className="edit-main" inert={locked}>
          <VideoEditorPreview projectId={projectId} state={state} player={player} px={px} zoom={zoom} />
          {cast ? (
            <VoiceCast
              {...{ state, voices, apply, configured, projectId, setDesigning }}
              addVoice={(o) => setVoices((prev) => [o, ...prev.filter((v) => v.value !== o.value)])}
              focusLine={(c) => {
                select(c.id);
                player.seek(c.startMs);
              }}
              close={() => showCast(false)}
            />
          ) : (
            <VideoEditorInspector
              key={selected.id}
              item={selected}
              state={state}
              apply={apply}
              shots={media.shots}
              player={player}
              voices={voices}
            />
          )}
        </div>
        <EditTools {...{ locked, session, selected, problem, snap, setSnap, cutOrCopy, remove }} />
        <VideoEditorTimeline
          locked={locked}
          player={player}
          state={state}
          selected={selected.id}
          select={select}
          px={px}
          projectId={projectId}
          apply={apply}
          preview={session.preview}
          snap={snap}
          add={add}
        />
      </DialogContent>
    </Dialog>
  );
}
