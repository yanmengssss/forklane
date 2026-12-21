import { useState } from "react";
import { Button } from "../../../../components/ui/button";
import { Input } from "../../../../components/ui/input";
import { Label } from "../../../../components/ui/label";
import { Textarea } from "../../../../components/ui/textarea";
import { message } from "../../../../components/message";
import { errorMessage } from "../../../../utils/request";
import { designVoice } from "../../api/audioPreview";
import { COSY_MODELS, COSY_MODES } from "../../enum/cosyVoice";
import type { Option } from "../../types/timeline";
import { cosyModel, rememberVoice } from "../../utils/cosyVoice";
import { ChoiceField } from "./VideoEditorMusicInspector";

export type CosyProps = {
  configured: boolean;
  projectId: string;
  setDesigning: (b: boolean) => void;
  addVoice: (o: Option) => void;
};
type Props = CosyProps & { actors: string[]; assign: (id: string, actor?: string) => void };

// CosyVoicePanel lets editors register a matching ID or explicitly request a new Bailian voice.
export function CosyVoicePanel({ actors, assign, projectId, addVoice, configured, setDesigning }: Props) {
  const [model, choose] = useState<string>(COSY_MODELS[0].value);
  const [mode, change] = useState<string>(COSY_MODES[0].value);
  const [name, rename] = useState("");
  const [prompt, describe] = useState("");
  const [text, edit] = useState("雨刚停，渡口的灯还亮着。别着急，我们等下一班船。");
  const [id, input] = useState("");
  const [open, toggle] = useState(false);
  const [target, select] = useState("default");
  const [result, show] = useState<{ id: string; preview: string }>();
  const [busy, loading] = useState(false);
  const create = mode === COSY_MODES[0].value;
  const selected = COSY_MODELS.find((m) => m.value === model)!;
  const valid = create ? !!prompt.trim() && text.trim().length >= 15 : cosyModel(id.trim())?.value === model;

  // Register saves only a model-matched ID and keeps design preview separate from final speech.
  async function register() {
    if (!configured || busy || !valid) return;
    loading(true);
    setDesigning(true);
    try {
      const data = create ? await designVoice(model, prompt.trim(), text.trim()) : { id: id.trim(), preview: "" };
      if (cosyModel(data.id)?.value !== model) throw new Error("该音色与模型不匹配");
      const opt = { value: data.id, label: "百炼 " + selected.short + " · " + (name.trim() || data.id.slice(-10)) };
      addVoice(opt);
      try {
        rememberVoice(projectId, opt);
      } catch {
        message.warning("本机无法保存别名，请保留音色 ID");
      }
      show(data);
      message.success("音色已加入当前项目的本机列表，可选择角色应用");
    } catch (err) {
      message.error(errorMessage(err));
    } finally {
      loading(false);
      setDesigning(false);
    }
  }

  return (
    <section className="grid min-w-0 gap-3 rounded-lg bg-white/5 p-3">
      <div className="flex items-center justify-between gap-2">
        <strong>阿里云百炼</strong>
        <span className={configured ? "text-teal-300" : "text-amber-300"}>{configured ? "已配置密钥" : "未配置密钥"}</span>
      </div>
      <p>CosyVoice 3.5 Plus / Flash 使用各自的设计或复刻音色。</p>
      {!configured && <p>请配置服务端 cosyVoice.key 后重启服务。</p>}
      <Button size="sm" variant="secondary" aria-expanded={open} onClick={() => toggle(!open)}>
        {open ? "收起音色管理" : "设计或添加音色"}
      </Button>
      {open && (
        <>
          <ChoiceField
            label="百炼模型"
            value={model}
            options={COSY_MODELS}
            set={(v) => {
              choose(v);
              show(undefined);
            }}
          />
          <ChoiceField
            label="音色来源"
            value={mode}
            options={COSY_MODES}
            set={(v) => {
              change(v);
              show(undefined);
            }}
          />
          <Label>
            音色名称
            <Input value={name} onChange={(e) => rename(e.target.value)} placeholder="例如 老范 · 低沉沙哑" maxLength={32} />
          </Label>
          {create ? (
            <>
              <Label>
                声音描述
                <Textarea
                  placeholder="中年男声，略带沙哑，语气克制，像在耳边说话"
                  maxLength={500}
                  value={prompt}
                  onChange={(e) => describe(e.target.value)}
                />
              </Label>
              <Label>
                中文试听台词
                <Textarea
                  placeholder="请输入 15 至 200 字中文台词"
                  value={text}
                  maxLength={200}
                  onChange={(e) => edit(e.target.value)}
                />
              </Label>
              <p>创建会将描述和台词发给百炼，在当前业务空间保存新音色。后续合成按量计费。</p>
            </>
          ) : (
            <>
              <Label>
                百炼 Voice ID
                <Input value={id} onChange={(e) => input(e.target.value)} placeholder={model + "-…"} maxLength={190} />
              </Label>
              {id && !valid && <p>请填写以 {model}- 开头的音色 ID。</p>}
            </>
          )}
          <Button size="sm" disabled={!configured || busy || !valid} onClick={() => void register()}>
            {busy ? "创建中…" : create ? "创建百炼音色并试听" : "添加已有音色"}
          </Button>
          {result && (
            <>
              <Label>
                Voice ID
                <Input value={result.id} readOnly onFocus={(e) => e.currentTarget.select()} />
              </Label>
              {result.preview && (
                <audio className="w-full" aria-label="百炼音色试听" controls src={"data:audio/wav;base64," + result.preview} />
              )}
              <ChoiceField
                label="应用到"
                value={target}
                options={[
                  { value: "default", label: "默认旁白" },
                  ...actors.map((actor) => ({ value: "role:" + actor, label: actor })),
                ]}
                set={select}
              />
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  assign(result.id, target === "default" ? undefined : target.slice(5));
                  toggle(false);
                }}
              >
                应用音色
              </Button>
            </>
          )}
        </>
      )}
    </section>
  );
}
