import { Button } from "../../../../components/ui/button";
import { Label } from "../../../../components/ui/label";
import { Input } from "../../../../components/ui/input";
import { Textarea } from "../../../../components/ui/textarea";
import { cosyModel, directionLength } from "../../utils/cosyVoice";
import { COSY_PITCH } from "../../enum/cosyVoice";
import { PictureFields } from "./PictureFields";
import { Checkbox } from "../../../../components/ui/checkbox";
import { Headphones, Mic } from "lucide-react";
import { VOICE_RATE_OPTIONS, VOICE_PITCH_OPTIONS, BGM_MOOD_OPTIONS, AMBIENCE_OPTIONS } from "../../enum/audio";
import { TRACKS, EMOTIONS, TEXT_COLORS, POSITIONS } from "../../enum/timeline";
import type { TimelineState, Slice, Option, Span } from "../../types/timeline";
import type { ShotImage } from "../../utils/projectMedia";
import { patchSpan, changeVoiceDefault } from "../../utils/timelineEdit";
import { duration, effectiveVoice, clock } from "../../utils/videoTimeline";
import { audioUrl } from "../../api/audioPreview";
import type { Playback } from "./useVideoEditorPlayback";
import { ChoiceField as Choice, NumericField as NumberField } from "./VideoEditorMusicInspector";

type Props = {
  state: TimelineState;
  item: Slice;
  apply: (s: TimelineState) => void;
  player: Playback;
  shots: ShotImage[];
  voices: Option[];
};

// VideoEditorInspector presents only controls applicable to the selected track.
export function VideoEditorInspector({ state, item, apply, player, shots, voices }: Props) {
  const { picture: f, span: c } = item;
  const total = duration(state);
  const index = f ? state.frames.indexOf(f) : -1;
  const at = clock(item.startMs);
  const end = clock(item.startMs + item.durationMs);
  const sample = c && player.samples[audioUrl(c)];
  const voice = c ? effectiveVoice(c, state.audio) : "";
  const cosy = cosyModel(voice);
  const dramatic = voice.startsWith("minimax:");
  const presets = c?.kind === "bgm" ? BGM_MOOD_OPTIONS : AMBIENCE_OPTIONS;
  // Update patches the current timed region without affecting neighboring tracks.
  function update(patch: Partial<Span>) {
    apply(patchSpan(state, item.id, patch));
  }
  return (
    <aside className="edit-inspector" aria-label="片段属性">
      <div className="flex items-center justify-between gap-2">
        <strong style={{ color: TRACKS[item.kind].color }}>
          {TRACKS[item.kind].label} {f ? index + 1 : "片段"}
        </strong>
        <span className="font-mono text-[11px] text-slate-400">
          {at} – {end}
        </span>
      </div>
      {f && <PictureFields f={f} apply={apply} state={state} shots={shots} />}
      {c && (
        <>
          <div className="edit-fields">
            <NumberField
              label="开始 (ms)"
              value={c.startMs}
              max={Math.max(0, total - c.durationMs)}
              set={(startMs) => update({ startMs })}
            />
            <NumberField
              label="持续 (ms)"
              value={c.durationMs}
              min={50}
              max={Math.max(50, total - c.startMs)}
              set={(durationMs) => update({ durationMs })}
            />
          </div>
          {c.kind === "subtitle" && (
            <>
              <Label>
                字幕内容
                <Textarea
                  rows={2}
                  value={c.text || ""}
                  maxLength={200}
                  placeholder="输入画面字幕，不影响配音"
                  onChange={(e) => update({ text: e.target.value })}
                />
              </Label>
              <div className="edit-fields">
                <NumberField label="字号 (720p)" min={18} max={88} value={c.size || 38} set={(size) => update({ size })} />
                <Choice
                  label="位置"
                  value={c.position || "bottom"}
                  options={POSITIONS}
                  set={(position) => update({ position })}
                />
                <Choice label="颜色" value={c.color || "#FFFFFF"} options={TEXT_COLORS} set={(color) => update({ color })} />
                <Choice
                  label="字重"
                  value={c.font || "regular"}
                  options={[
                    { label: "常规", value: "regular" },
                    { label: "粗体", value: "bold" },
                  ]}
                  set={(font) => update({ font })}
                />
              </div>
            </>
          )}
          {c.kind === "voice" && !c.name && (
            <>
              {!dramatic && <p>{cosy ? "百炼 · " + cosy.label : "当前使用 Edge TTS。点击顶部「TTS 音色」添加百炼音色。"}</p>}
              <Label>
                配音台词
                <Textarea
                  rows={2}
                  placeholder="输入这一句要读的内容"
                  maxLength={200}
                  value={c.text || ""}
                  onChange={(e) => update({ text: e.target.value })}
                />
              </Label>
              <div className="edit-fields">
                <Label>
                  说话人
                  <Input
                    value={c.speaker || ""}
                    maxLength={32}
                    placeholder="旁白 / 角色名"
                    onChange={(e) => update({ speaker: e.target.value })}
                  />
                </Label>
                {!cosy && (
                  <Choice
                    label="情绪"
                    value={dramatic ? c.emotion || "auto" : "auto"}
                    options={dramatic ? EMOTIONS : [{ label: "跟随朗读", value: "auto" }]}
                    set={(e) => update({ emotion: e === "auto" ? "" : e })}
                  />
                )}
              </div>
              <Choice
                label="TTS · 本句音色"
                value={c.voice || "default"}
                options={[
                  {
                    value: "default",
                    label:
                      "继承 · " +
                      (voices.find((v) => v.value === effectiveVoice({ ...c, voice: "" }, state.audio))?.label || "默认旁白"),
                  },
                  ...voices,
                ]}
                set={(v) => update({ voice: v === "default" ? "" : v, emotion: "" })}
              />
              {cosy && (
                <Label>
                  表演指令 · {directionLength(c.instruction)}/100
                  <Textarea
                    rows={2}
                    value={c.instruction || ""}
                    placeholder="压低声音，前半句迟疑，最后几个字加重语气"
                    onChange={(e) => {
                      if (directionLength(e.target.value) <= 100) update({ instruction: e.target.value });
                    }}
                  />
                  <span className="text-xs">汉字计 2 个字符，留空由模型自动演绎</span>
                </Label>
              )}
              <div className="edit-fields">
                <Choice label="语速" value={c.rate || "+0%"} options={VOICE_RATE_OPTIONS} set={(rate) => update({ rate })} />
                <Choice
                  label="音调"
                  value={c.pitch || "+0Hz"}
                  options={cosy ? COSY_PITCH : VOICE_PITCH_OPTIONS}
                  set={(pitch) => update({ pitch })}
                />
              </div>
              {c.speaker && (
                <Button size="sm" variant="secondary" onClick={() => apply(changeVoiceDefault(state, voice, c.speaker))}>
                  设为本节点「{c.speaker}」默认音色
                </Button>
              )}
              <div className="edit-fields">
                <Button size="sm" disabled={!c.text?.trim()} onClick={() => void player.prepare(c)}>
                  <Headphones />
                  {c.asset ? "试听原声" : "生成并试听"}
                </Button>
                <Button variant="secondary" size="sm" disabled={!c.asset} onClick={() => void player.prepare(c, true)}>
                  <Mic />
                  重新合成
                </Button>
              </div>
            </>
          )}
          {c.kind !== "subtitle" && (
            <>
              {c.kind !== "voice" && (
                <Choice
                  label="音频预设"
                  options={[
                    ...(c.name ? [{ label: c.name, value: "upload" }] : []),
                    ...presets.filter((p) => p.value !== "none"),
                  ]}
                  value={c.name ? "upload" : c.preset || "rain"}
                  set={(preset) => {
                    if (preset !== "upload") update({ preset, name: undefined, asset: undefined, offsetMs: 0 });
                  }}
                />
              )}
              {c.name && <p className="break-all">{c.name}</p>}
              {(c.kind !== "voice" || c.name) && (
                <Button size="sm" variant="secondary" onClick={() => void player.prepare(c)}>
                  <Headphones />
                  试听原始素材
                </Button>
              )}
              {sample && (
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() =>
                    update({ durationMs: Math.min(total - c.startMs, Math.max(50, sample.duration - (c.offsetMs || 0))) })
                  }
                >
                  匹配音频长度 · {clock(sample.duration)}
                </Button>
              )}
              <div className="edit-fields">
                <NumberField label="音量 (%)" max={200} value={c.volume} set={(volume) => update({ volume })} />
                <NumberField
                  label="源音频起点 (ms)"
                  max={3600000}
                  value={c.offsetMs || 0}
                  set={(offsetMs) => update({ offsetMs })}
                />
                <NumberField
                  label="淡入 (ms)"
                  max={c.durationMs}
                  value={c.fadeInMs || 0}
                  set={(fadeInMs) => update({ fadeInMs })}
                />
                <NumberField
                  label="淡出 (ms)"
                  max={c.durationMs}
                  value={c.fadeOutMs || 0}
                  set={(fadeOutMs) => update({ fadeOutMs })}
                />
              </div>
              <Label>
                上传替换 · MP3 / WAV
                <Input
                  type="file"
                  accept=".mp3,.wav"
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    if (file) void player.importSound(c, file);
                    e.target.value = "";
                  }}
                />
              </Label>
              {c.name && c.kind === "voice" && (
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => update({ asset: undefined, name: undefined, offsetMs: 0 })}
                >
                  切回文字配音
                </Button>
              )}
            </>
          )}
          <Label className="edit-check">
            <Checkbox checked={!!c.muted} onCheckedChange={(v) => update({ muted: v === true })} />
            {c.kind === "subtitle" ? "隐藏字幕" : "片段静音"}
          </Label>
        </>
      )}
      <div className="border-t border-white/10 pt-3">
        <Choice
          label="本节点默认旁白"
          options={voices}
          value={state.audio.narratorVoice}
          set={(next) => apply(changeVoiceDefault(state, next))}
        />
      </div>
    </aside>
  );
}
