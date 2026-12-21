import { useEffect, useState } from "react";
import { Button } from "../../../components/ui/button";
import { Badge } from "../../../components/ui/badge";
import { Card } from "../../../components/ui/card";
import { Label } from "../../../components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "../../../components/ui/select";
import { Textarea } from "../../../components/ui/textarea";
import { ART_ASSET_LABEL } from "../enum/artAssets";
import { VOICE_OPTIONS, loadCharacterVoices, saveCharacterVoice } from "../enum/audio";
import { JOB_STATUS, JOB_STATUS_LABEL } from "../enum/jobs";
import type { ChatJob } from "../types/api";
import type { ArtAsset } from "../utils/artAssets";
import { mediaFileUrl } from "../utils/taskPresentation";

type Props = {
  asset: ArtAsset;
  projectId: string;
  busy: boolean;
  onGenerate: (asset: ArtAsset, source: ChatJob, prompt: string) => Promise<boolean>;
  onSelect: (asset: ArtAsset, job: ChatJob) => Promise<void>;
};

// ArtAssetCard shows one consistency asset, its image versions, and editable generation prompt.
export function ArtAssetCard({ asset, projectId, busy, onGenerate, onSelect }: Props) {
  const [viewId, setViewId] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [prompt, setPrompt] = useState("");
  const [voice, setVoice] = useState(() => loadCharacterVoices(projectId)[asset.name] || "default");
  const viewed = asset.versions.find((job) => job.id === viewId) || asset.selected || asset.versions[0];
  const hasPending = asset.versions.some((job) => job.status !== JOB_STATUS.SUCCEEDED && job.status !== JOB_STATUS.FAILED && job.status !== JOB_STATUS.CANCELLED);

  useEffect(() => {
    if (!editing) setPrompt(viewed?.input?.prompt || "");
  }, [editing, viewed?.id, viewed?.input?.prompt]);

  // SubmitPrompt creates a new version while retaining every previous image.
  async function submitPrompt(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!viewed || !prompt.trim()) return;
    if (await onGenerate(asset, viewed, prompt.trim())) setEditing(false);
  }

  return (
    <Card className="min-w-0 gap-3 border-border bg-card p-4 text-foreground">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <Badge variant="secondary">{ART_ASSET_LABEL[asset.kind]}</Badge>
          <h3 className="mt-2 break-words font-semibold">{asset.name}</h3>
          <p className="break-all text-xs text-muted-foreground">{asset.id}</p>
        </div>
        <Badge variant="outline">{asset.versions.length} 个版本</Badge>
      </div>
      {asset.description && <p className="text-sm text-foreground">{asset.description}</p>}
      {asset.kind === "character" && (
        <div className="flex items-center justify-between gap-2 rounded-lg bg-secondary px-3 py-2">
          <span className="text-xs text-muted-foreground">角色配音（全剧复用）</span>
          <Select
            value={voice}
            onValueChange={(value) => {
              setVoice(value);
              saveCharacterVoice(projectId, asset.name, value);
            }}
          >
            <SelectTrigger size="sm" aria-label={`${asset.name}的角色配音`} className="h-7 w-40 border-border bg-card px-2 text-xs text-foreground">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="default">跟随旁白默认</SelectItem>
              {VOICE_OPTIONS.map((opt) => (
                <SelectItem key={opt.value} value={opt.value}>{opt.label}</SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}
      {asset.outdated && <Badge variant="secondary">沿用已有参考图 · 待复核</Badge>}
      {viewed?.status === JOB_STATUS.SUCCEEDED ? (
        <img src={mediaFileUrl(projectId, viewed.id)} alt={`${asset.name}的参考图`} className="aspect-video w-full rounded-lg bg-background object-contain" />
      ) : <div className="flex aspect-video items-center justify-center rounded-lg bg-background text-sm text-muted-foreground">{viewed ? JOB_STATUS_LABEL[viewed.status as keyof typeof JOB_STATUS_LABEL] || viewed.status : "暂无参考图"}</div>}
      <div className="flex flex-wrap gap-2" aria-label={`${asset.name}的图片版本`}>
        {asset.versions.map((job, index) => (
          <Button key={job.id} type="button" size="sm" variant={viewed?.id === job.id ? "secondary" : "ghost"} onClick={() => { setViewId(job.id); setEditing(false); }}>
            版本 {asset.versions.length - index}{asset.selected?.id === job.id ? " · 当前选用" : ""}
          </Button>
        ))}
      </div>
      {viewed && <div className="space-y-2">
        <div className="flex items-center justify-between gap-2">
          <Label htmlFor={`prompt-${viewed.id}`}>生图提示词</Label>
          {!editing && <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(true)}>修改提示词</Button>}
        </div>
        {editing ? <form onSubmit={(event) => void submitPrompt(event)} className="space-y-3">
          <Textarea id={`prompt-${viewed.id}`} value={prompt} onChange={(event) => setPrompt(event.target.value)} maxLength={4000} rows={5} className="resize-y border-transparent bg-secondary px-3 py-3 focus-visible:border-transparent focus-visible:ring-2" />
          <div className="flex gap-2">
            <Button type="submit" disabled={busy || hasPending || !prompt.trim() || viewed.status !== JOB_STATUS.SUCCEEDED}>生成新版本</Button>
            <Button type="button" variant="ghost" onClick={() => setEditing(false)}>取消</Button>
          </div>
        </form> : <p id={`prompt-${viewed.id}`} className="max-h-32 overflow-y-auto whitespace-pre-wrap break-words rounded-lg bg-secondary p-3 text-sm text-foreground">{viewed.input?.prompt || "暂无提示词"}</p>}
        {viewed.status === JOB_STATUS.SUCCEEDED && asset.selected?.id !== viewed.id && <Button type="button" variant="secondary" size="sm" disabled={busy} onClick={() => void onSelect(asset, viewed)}>选用此版本</Button>}
      </div>}
    </Card>
  );
}
