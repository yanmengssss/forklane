import { useEffect, useState } from "react";
import { Clapperboard, Film } from "lucide-react";
import { Button } from "../../../components/ui/button";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { renderNodeVideo } from "../api/media";
import { readVoiceLibrary, mergeVoices, preferredVoice, cosyModel } from "../utils/cosyVoice";
import { listVoices, readTimeline } from "../api/audioPreview";
import { AMBIENCE_OPTIONS, BGM_MOOD_OPTIONS, VOICE_OPTIONS, loadCharacterVoices } from "../enum/audio";
import type { NodeMedia } from "../utils/projectMedia";
import { VideoEditorDialog } from "./video-editor/VideoEditorDialog";
import { ChoiceField } from "./video-editor/VideoEditorMusicInspector";

type Props = { projectId: string; revisionId?: string; nodeId: string; sceneTitle: string; lines: string[]; media?: NodeMedia };

// NodeVideoAction keeps quick synthesis and the multitrack studio outside the clipped picture preview.
export function NodeVideoAction({ projectId, revisionId, nodeId, sceneTitle, lines, media }: Props) {
  const [open, setOpen] = useState(false);
  const [quick, setQuick] = useState(false);
  const [busy, setBusy] = useState(false);
  const [mood, setMood] = useState(media?.videoAudio?.mood || "calm");
  const [ambience, setAmbience] = useState(media?.videoAudio?.ambience || "none");
  const [picked, setNarrator] = useState("");
  const [catalogue, load] = useState<Awaited<ReturnType<typeof listVoices>>>();
  useEffect(() => {
    if (!open && !quick) return;
    let active = true;
    void listVoices()
      .then((value) => {
        if (active) load(value);
      })
      .catch(() => {
        if (active) {
          load({ configured: false, items: [] });
          message.warning("音色服务暂不可用，请检查后端连接");
        }
      });
    return () => {
      active = false;
    };
  }, [open, quick, projectId]);
  const shared = (catalogue?.items || []).filter((v) => cosyModel(v.value));
  const local = readVoiceLibrary(projectId);
  const narrator = picked || media?.videoAudio?.narratorVoice || preferredVoice(shared);
  const options = mergeVoices(local, shared, VOICE_OPTIONS);
  if (!options.some((o) => o.value === narrator)) options.push({ value: narrator, label: narrator });
  const count = media?.shots.length || 0;
  // RenderQuick protects saved editorial decisions from accidental replacement with default parameters.
  async function renderQuick() {
    if (!revisionId || !media || busy) return;
    setBusy(true);
    try {
      const draft = await readTimeline({ projectId, revisionId, nodeId });
      if (draft.version || media.videoAudio?.edit) {
        message.info("该节点已有多轨工程，请在剪辑台确认后导出");
        setOpen(true);
        return;
      }
      await renderNodeVideo(projectId, revisionId, nodeId, media.shots, crypto.randomUUID(), {
        narratorVoice: narrator,
        mood,
        ambience,
        characterVoices: loadCharacterVoices(projectId),
      });
      message.success("视频已提交，可在任务中心查看");
    } catch (err) {
      message.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="mt-2 space-y-2">
      <div className="flex items-center gap-2">
        <Button size="sm" className="min-w-0 flex-1" disabled={!count || !revisionId} onClick={() => setOpen(true)}>
          <Clapperboard />
          视频剪辑台 · {count ? "配音与合成" : "等待分镜"}
        </Button>
        {count > 1 && (
          <Button size="sm" variant="secondary" aria-expanded={quick} onClick={() => setQuick(!quick)}>
            快捷合成
          </Button>
        )}
      </div>
      {quick && (
        <div className="grid grid-cols-2 gap-3 rounded-md bg-muted p-3">
          <ChoiceField label="旁白音色" options={options} value={narrator} set={setNarrator} />
          <ChoiceField label="氛围配乐" options={BGM_MOOD_OPTIONS} value={mood} set={setMood} />
          <ChoiceField label="环境音" options={AMBIENCE_OPTIONS} value={ambience} set={setAmbience} />
          <Button
            className="self-end"
            size="sm"
            variant="secondary"
            disabled={busy || !revisionId || !catalogue}
            onClick={() => void renderQuick()}
          >
            <Film />
            合成 {count} 镜
          </Button>
        </div>
      )}
      {open && !catalogue && <p className="text-xs text-muted-foreground">正在读取可用音色…</p>}
      {open && catalogue && media && count > 0 && revisionId && (
        <VideoEditorDialog
          key={projectId + revisionId + nodeId}
          catalogue={catalogue}
          projectId={projectId}
          revisionId={revisionId}
          nodeId={nodeId}
          sceneTitle={sceneTitle}
          lines={lines}
          media={media}
          onClose={() => setOpen(false)}
        />
      )}
    </div>
  );
}
