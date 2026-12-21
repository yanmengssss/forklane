import { CosyVoicePanel, type CosyProps } from "./CosyVoicePanel";
import { Button } from "../../../../components/ui/button";
import type { TimelineState, Span, Option } from "../../types/timeline";
import { changeVoiceDefault } from "../../utils/timelineEdit";
import { ChoiceField } from "./VideoEditorMusicInspector";

type Props = CosyProps & {
  state: TimelineState;
  voices: Option[];
  apply: (s: TimelineState) => void;
  focusLine: (clip: Span) => void;
  close: () => void;
};

// VoiceCast exposes node-wide defaults and a shortcut to audition each speaker's dialogue.
export function VoiceCast({ state, voices, apply, focusLine, close, ...cosy }: Props) {
  const { audio } = state;
  const speech = audio.edit.tracks.filter((c) => c.kind === "voice" && !c.name).sort((a, b) => a.startMs - b.startMs);
  const actors = Array.from(new Set(speech.map((c) => c.speaker || "").filter(Boolean)));
  return (
    <aside className="edit-inspector" aria-label="TTS 音色配置">
      <div className="flex items-center justify-between">
        <strong>本节点配音 · {speech.length} 句</strong>
        <Button size="sm" variant="ghost" onClick={close}>
          返回片段
        </Button>
      </div>
      <CosyVoicePanel {...cosy} actors={actors} assign={(voice, actor) => apply(changeVoiceDefault(state, voice, actor))} />
      <ChoiceField
        label="默认旁白"
        value={audio.narratorVoice}
        options={voices}
        set={(v) => apply(changeVoiceDefault(state, v))}
      />
      <p>角色默认音色用于继承设置的台词。更换后需重新生成受影响的配音，单句指定的音色和上传录音会保留。</p>
      {["", ...actors].map((actor) => {
        const lines = speech.filter((c) => (c.speaker || "") === actor);
        if (!lines.length) return null;
        const overrides = lines.filter((c) => c.voice).length;
        return (
          <div key={actor} className="grid gap-2 border-t border-white/10 pt-3">
            {actor ? (
              <ChoiceField
                label={actor + " · " + lines.length + " 句"}
                value={(Object.hasOwn(audio.characterVoices, actor) && audio.characterVoices[actor]) || "inherit"}
                options={[{ value: "inherit", label: "跟随默认旁白" }, ...voices]}
                set={(v) => apply(changeVoiceDefault(state, v === "inherit" ? "" : v, actor))}
              />
            ) : (
              <strong>旁白 · {lines.length} 句</strong>
            )}
            {!!overrides && <p>{overrides} 句已单独指定音色</p>}
            <Button variant="secondary" size="sm" className="min-w-0 justify-start" onClick={() => focusLine(lines[0])}>
              <span className="truncate">编辑与试听 · {lines[0].text || "新台词"}</span>
            </Button>
          </div>
        );
      })}
      {!speech.length && <p>点击时间轴「人声」旁的加号添加台词。</p>}
    </aside>
  );
}
