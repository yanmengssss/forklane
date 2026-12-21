import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "../../../components/ui";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "../../../components/ui/dialog";
import { Label } from "../../../components/ui/label";
import { Textarea } from "../../../components/ui/textarea";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { listAssetLinks } from "../api/artAssets";
import { generateShotVersion } from "../api/storyboardImages";
import type { AssetImageLink } from "../types/api";
import { availableShotAssets } from "../utils/artAssets";
import type { ShotImage } from "../utils/projectMedia";
import { ShotReferencePicker } from "./ShotReferencePicker";

// ShotGallery lists one node's saved storyboard images and opens each frame for inspection.
export function ShotGallery({ title, shots, projectId }: { title: string; shots: ShotImage[]; projectId: string }) {
  const [selected, setSelected] = useState<number | null>(null);
  const [editing, setEditing] = useState(false);
  const [prompt, setPrompt] = useState("");
  const [links, setLinks] = useState<AssetImageLink[]>([]);
  const [loadedProjectId, setLoadedProjectId] = useState<string | null>(null);
  const [referenceAssetIds, setReferenceAssetIds] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const active = selected === null ? null : shots[selected];
  useEffect(() => {
    setEditing(false);
    setPrompt(active?.prompt || "");
    setReferenceAssetIds(active?.referenceAssetIds || []);
  }, [active?.id]);
  useEffect(() => {
    let current = true;
    void listAssetLinks(projectId)
      .then((items) => { if (current) { setLinks(items); setLoadedProjectId(projectId); } })
      .catch((error) => { if (current) { setLoadedProjectId(projectId); message.error(errorMessage(error)); } });
    return () => { current = false; };
  }, [projectId]);
  const assetsLoading = loadedProjectId !== projectId;
  const assets = assetsLoading ? [] : availableShotAssets(links);
  const referencesChanged = active && [...referenceAssetIds].sort().join("\0") !== [...(active.referenceAssetIds || [])].sort().join("\0");

  // RegenerateShot submits the selected frame's current prompt and asset references as a new image version.
  async function regenerateShot(preserveComposition = false) {
    if (!active || !prompt.trim()) return;
    setSubmitting(true);
    try {
      await generateShotVersion(projectId, active.id, prompt.trim(), referenceAssetIds, crypto.randomUUID(), preserveComposition);
      setEditing(false);
      message.success(
        preserveComposition
          ? "已提交保留构图的局部纠偏任务；完成后画面会更新，视频需要重新生成"
          : "镜头新版本已提交；完成后画面会更新，视频需要重新生成",
      );
    } catch (error) { message.error(errorMessage(error)); }
    finally { setSubmitting(false); }
  }
  if (!shots.length) return null;
  return (
    <section aria-label={`${title}的分镜图片`}>
      <div className="grid grid-cols-3 gap-2">
        {shots.map((shot, index) => (
          <Button
            key={shot.id}
            type="button"
            variant="ghost"
            className="shot-tile h-auto min-w-0 flex-col gap-1"
            aria-label={`查看${title}的第 ${index + 1} 张分镜图，字幕：${shot.subtitle || "未标注"}，展示 ${shot.durationSeconds || 4} 秒`}
            onClick={() => setSelected(index)}
          >
            <img loading="lazy" src={shot.url} alt="" className="aspect-video w-full rounded object-cover" />
            <span className="text-xs">镜头 {index + 1} · {shot.durationSeconds || 4} 秒</span>
          </Button>
        ))}
      </div>
      {shots.some((shot) => shot.simulated) && <p className="mt-2 text-xs text-muted-foreground">当前图片为生图模拟素材</p>}
      {shots.some((shot) => shot.outdated) && <p className="mt-2 text-xs text-muted-foreground">沿用之前版本的分镜，请核对剧情变化。</p>}
      <Dialog open={selected !== null} onOpenChange={(open) => { if (!open) setSelected(null); }}>
        <DialogContent className="flex max-h-[95vh] w-[min(96vw,1000px)] max-w-none flex-col gap-3 overflow-hidden border-border bg-card text-foreground sm:max-w-none">
          <DialogHeader className="shrink-0">
            <DialogTitle>{title} · 镜头 {selected === null ? "" : selected + 1}/{shots.length}</DialogTitle>
            <DialogDescription>{active?.simulated ? "生图模拟素材" : "已生成的分镜图片"}</DialogDescription>
          </DialogHeader>
          <div className="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
          {active && <img src={active.url} alt={`${title}的第 ${selected! + 1} 张分镜图`} className="max-h-[55vh] w-full rounded-lg object-contain" />}
          {active && <p className="text-sm text-foreground">字幕：{active.subtitle || "当前镜头未标注字幕"} · 展示 {active.durationSeconds || 4} 秒</p>}
          {active && <section className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor={`shot-prompt-${active.id}`}>生图提示词</Label>
              {!editing && <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(true)}>修改提示词</Button>}
            </div>
            {editing ? <form id={`shot-regenerate-${active.id}`} onSubmit={(event) => { event.preventDefault(); void regenerateShot(); }} className="space-y-3">
              <Textarea id={`shot-prompt-${active.id}`} value={prompt} onChange={(event) => setPrompt(event.target.value)} maxLength={4000} rows={5} className="resize-y border-transparent bg-secondary px-3 py-3 focus-visible:border-transparent focus-visible:ring-2" />
              <ShotReferencePicker shotId={active.id} assets={assets} selectedIds={referenceAssetIds} onChange={setReferenceAssetIds} loading={assetsLoading} />
            </form> : <>
              <p id={`shot-prompt-${active.id}`} className="max-h-28 overflow-y-auto whitespace-pre-wrap break-words rounded-lg bg-secondary p-3 text-sm">{active.prompt || "暂无提示词"}</p>
              <ShotReferencePicker shotId={active.id} assets={assets} selectedIds={referenceAssetIds} onChange={(ids) => { setReferenceAssetIds(ids); setEditing(true); }} loading={assetsLoading} />
            </>}
          </section>}
          </div>
          <DialogFooter className="-mx-4 -mb-4 shrink-0 flex-col gap-2 border-t border-border bg-card px-4 py-3 sm:flex-col">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-xs text-muted-foreground">{referencesChanged ? "资产选择将在重新生图时生效" : "重新生图会创建此镜头的新版本"}</p>
              <div className="flex items-center gap-2">
                {editing && <Button type="button" variant="ghost" onClick={() => { setEditing(false); setPrompt(active?.prompt || ""); setReferenceAssetIds(active?.referenceAssetIds || []); }}>取消修改</Button>}
                <Button type="button" variant="secondary" disabled={submitting || !prompt.trim()} onClick={() => void regenerateShot(true)}>{submitting ? "正在提交…" : "保留构图纠偏"}</Button>
                <Button type={editing ? "submit" : "button"} form={editing ? `shot-regenerate-${active?.id}` : undefined} disabled={submitting || !prompt.trim()} onClick={editing ? undefined : () => void regenerateShot(false)}>{submitting ? "正在提交…" : editing ? "保存修改并重新生图" : "重新生图"}</Button>
              </div>
            </div>
            <div className="flex items-center justify-between gap-2">
            <Button type="button" variant="secondary" disabled={selected === 0} onClick={() => setSelected((value) => value === null ? null : value - 1)}><ChevronLeft size={16} /> 上一镜</Button>
            <span className="text-xs text-muted-foreground">{active?.shotId}</span>
            <Button type="button" variant="secondary" disabled={selected === shots.length - 1} onClick={() => setSelected((value) => value === null ? null : value + 1)}>下一镜 <ChevronRight size={16} /></Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
