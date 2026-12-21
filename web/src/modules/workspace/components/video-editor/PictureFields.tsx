import { Button } from "../../../../components/ui/button";
import { Label } from "../../../../components/ui/label";
import { Checkbox } from "../../../../components/ui/checkbox";
import { ArrowLeft, ArrowRight } from "lucide-react";
import { MOTIONS } from "../../enum/timeline";
import type { TimelineState, Picture } from "../../types/timeline";
import type { ShotImage } from "../../utils/projectMedia";
import { patchPicture, reorder } from "../../utils/timelineEdit";
import { ChoiceField as Choice, NumericField as NumberField } from "./VideoEditorMusicInspector";

// PictureFields edits source, timing and motion without modifying independent dialogue.
export function PictureFields({
  state,
  f,
  shots,
  apply,
}: {
  state: TimelineState;
  f: Picture;
  shots: ShotImage[];
  apply: (s: TimelineState) => void;
}) {
  const index = state.frames.indexOf(f);
  return (
    <>
      <Choice
        label="替换分镜"
        value={f.imageJobId}
        options={shots.map((shot, i) => ({ value: shot.id, label: i + 1 + " · " + shot.shotId }))}
        set={(imageJobId) => {
          const shot = shots.find((s) => s.id === imageJobId)!;
          apply(patchPicture(state, f.clipId, { imageJobId, shotId: shot.shotId }));
        }}
      />
      <div className="edit-fields">
        <NumberField
          label="画面时长 (ms)"
          value={f.durationMs}
          min={100}
          max={60000}
          set={(durationMs) => apply(patchPicture(state, f.clipId, { durationMs }))}
        />
        <Choice
          label="镜头运动"
          value={f.motion || "off"}
          options={MOTIONS}
          set={(motion) => apply(patchPicture(state, f.clipId, { motion: motion === "off" ? "" : motion }))}
        />
      </div>
      <Label className="edit-check">
        <Checkbox
          checked={f.transition === "fade"}
          onCheckedChange={(v) => apply(patchPicture(state, f.clipId, { transition: v ? "fade" : "" }))}
        />
        淡入淡出转场
      </Label>
      <div className="edit-fields">
        <Button variant="secondary" size="sm" disabled={!index} onClick={() => apply(reorder(state, f.clipId, index - 1))}>
          <ArrowLeft />
          前移
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={index === state.frames.length - 1}
          onClick={() => apply(reorder(state, f.clipId, index + 1))}
        >
          后移
          <ArrowRight />
        </Button>
      </div>
      <p>拖动画面可换序，拖右端可调时长。人声和字幕保留原时间。</p>
    </>
  );
}
