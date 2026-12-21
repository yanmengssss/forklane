import { Copy, Magnet, Redo2, Scissors, Trash2, Undo2 } from "lucide-react";
import { Button } from "../../../../components/ui/button";
import { TRACKS } from "../../enum/timeline";
import type { Slice } from "../../types/timeline";
import { duration } from "../../utils/videoTimeline";
import { trimOverflow } from "../../utils/timelineEdit";
import type { useEditSession } from "./useEditSession";

type Props = {
  locked: boolean;
  session: ReturnType<typeof useEditSession>;
  selected: Slice;
  problem: string;
  snap: boolean;
  setSnap: (value: boolean) => void;
  cutOrCopy: (copy: boolean) => void;
  remove: () => void;
};

// EditTools groups operations that work on all selected clip types.
export function EditTools({ locked, session, selected, problem, snap, setSnap, cutOrCopy, remove }: Props) {
  const total = duration(session.state);
  const overflow = session.state.audio.edit.tracks.filter((c) => c.startMs + c.durationMs > total).length;
  return (
    <div className="edit-tools" inert={locked}>
      <Button
        size="icon-sm"
        variant="ghost"
        aria-label="撤销"
        title="撤销 Ctrl+Z"
        disabled={!session.canUndo}
        onClick={() => session.travel(true)}
      >
        <Undo2 />
      </Button>
      <Button
        size="icon-sm"
        variant="ghost"
        aria-label="重做"
        title="重做 Ctrl+Y"
        disabled={!session.canRedo}
        onClick={() => session.travel(false)}
      >
        <Redo2 />
      </Button>
      <Button size="sm" variant="ghost" onClick={() => cutOrCopy(false)} title="在播放头处分割 S">
        <Scissors />
        分割
      </Button>
      <Button size="sm" variant="ghost" onClick={() => cutOrCopy(true)} title="复制 Ctrl+D">
        <Copy />
        复制
      </Button>
      <Button size="sm" variant="ghost" onClick={remove} title="删除 Delete">
        <Trash2 />
        删除
      </Button>
      <Button
        size="sm"
        variant="ghost"
        aria-pressed={snap}
        className={snap ? "text-primary" : ""}
        onClick={() => setSnap(!snap)}
      >
        <Magnet />
        吸附{snap ? "开" : "关"}
      </Button>
      {!!overflow && (
        <Button
          variant="secondary"
          size="sm"
          className="text-amber-300"
          title="裁短跨过片尾的片段，移除完全超出的片段，可撤销"
          onClick={() => session.apply(trimOverflow(session.state))}
        >
          裁掉超出片尾的 {overflow} 段
        </Button>
      )}
      <span className={problem ? "text-amber-300" : "ml-auto text-slate-400"}>
        {problem || "已选" + TRACKS[selected.kind].label + " · 拖动片段移动，拖边缘裁剪"}
      </span>
    </div>
  );
}
