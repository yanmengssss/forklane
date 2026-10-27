import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "../../../components/ui";
import { Badge } from "../../../components/ui/badge";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "../../../components/ui/dialog";
import { Label } from "../../../components/ui/label";
import { Textarea } from "../../../components/ui/textarea";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { generateShotVersion } from "../api/storyboardImages";
import type { ShotImage } from "../utils/projectMedia";
import { ShotAssetToggle } from "./ShotAssetToggle";

// ShotGallery lists one node's saved storyboard images and opens each frame for inspection.
export function ShotGallery({ title, shots, projectId }: { title: string; shots: ShotImage[]; projectId: string }) {
  const [selected, setSelected] = useState<number | null>(null);
  const [editing, setEditing] = useState(false);
  const [prompt, setPrompt] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const active = selected === null ? null : shots[selected];
  useEffect(() => { if (!editing) setPrompt(active?.prompt || ""); }, [active?.id, active?.prompt, editing]);

  // SubmitPrompt generates a replacement image for the selected storyboard frame.
  async function submitPrompt(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!active || !prompt.trim()) return;
    setSubmitting(true);
    try {
      await generateShotVersion(projectId, active.id, prompt.trim(), crypto.randomUUID());
      setEditing(false);
      message.success("镜头新版本已提交；完成后画面会更新，视频需要重新生成");
    } catch (error) { message.error(errorMessage(error)); }
    finally { setSubmitting(false); }
  }
  if (!shots.length) return null;
  return (
    <section aria-label={`${title}的分镜图片`} className="mb-5 rounded-xl bg-[#101a33] p-3 text-[#f4f2ff]">
      <div className="mb-3 flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold">分镜图片</h3>
        <Badge variant="secondary">{shots.length} 张</Badge>
      </div>
      <div className="grid grid-cols-3 gap-2">
        {shots.map((shot, index) => (
          <Button
            key={shot.id}
            type="button"
            variant="ghost"
            className="h-auto min-w-0 flex-col gap-1 rounded-lg bg-[#1a294b] p-1.5 text-[#e8eaff] hover:bg-[#283b68]"
            aria-label={`查看${title}的第 ${index + 1} 张分镜图，字幕：${shot.subtitle || "未标注"}，展示 ${shot.durationSeconds || 4} 秒`}
            onClick={() => setSelected(index)}
          >
            <img src={shot.url} alt="" className="aspect-video w-full rounded object-cover" />
            <span className="text-[11px]">镜头 {index + 1} · {shot.durationSeconds || 4} 秒</span>
          </Button>
        ))}
      </div>
      {shots.some((shot) => shot.simulated) && <p className="mt-2 text-xs text-[#acb9d4]">当前图片为生图模拟素材</p>}
      <Dialog open={selected !== null} onOpenChange={(open) => { if (!open) setSelected(null); }}>
        <DialogContent className="w-[min(96vw,1000px)] max-w-none border-[#6674aa66] bg-[#111a32] text-[#f4f2ff] sm:max-w-none">
          <DialogHeader>
            <DialogTitle>{title} · 镜头 {selected === null ? "" : selected + 1}/{shots.length}</DialogTitle>
            <DialogDescription>{active?.simulated ? "生图模拟素材" : "已生成的分镜图片"}</DialogDescription>
          </DialogHeader>
          {active && <img src={active.url} alt={`${title}的第 ${selected! + 1} 张分镜图`} className="max-h-[72vh] w-full rounded-lg object-contain" />}
          {active && <p className="text-sm text-[#e8eaff]">字幕：{active.subtitle || "当前镜头未标注字幕"} · 展示 {active.durationSeconds || 4} 秒</p>}
          {active && <section className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor={`shot-prompt-${active.id}`}>生图提示词</Label>
              {!editing && <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(true)}>修改提示词</Button>}
            </div>
            {editing ? <form onSubmit={(event) => void submitPrompt(event)} className="space-y-3">
              <Textarea id={`shot-prompt-${active.id}`} value={prompt} onChange={(event) => setPrompt(event.target.value)} maxLength={4000} rows={5} className="resize-y border-transparent bg-[#101a33] px-3 py-3 focus-visible:border-transparent focus-visible:ring-2" />
              <div className="flex gap-2"><Button type="submit" disabled={submitting || !prompt.trim()}>重新生成此镜头</Button><Button type="button" variant="ghost" onClick={() => setEditing(false)}>取消</Button></div>
            </form> : <p id={`shot-prompt-${active.id}`} className="max-h-28 overflow-y-auto whitespace-pre-wrap break-words rounded-lg bg-[#101a33] p-3 text-sm">{active.prompt || "暂无提示词"}</p>}
          </section>}
          {active && <ShotAssetToggle key={active.id} projectId={projectId} title={title} shot={active} />}
          <div className="flex items-center justify-between">
            <Button type="button" variant="secondary" disabled={selected === 0} onClick={() => setSelected((value) => value === null ? null : value - 1)}><ChevronLeft size={16} /> 上一镜</Button>
            <span className="text-xs text-[#acb9d4]">{active?.shotId}</span>
            <Button type="button" variant="secondary" disabled={selected === shots.length - 1} onClick={() => setSelected((value) => value === null ? null : value + 1)}>下一镜 <ChevronRight size={16} /></Button>
          </div>
        </DialogContent>
      </Dialog>
    </section>
  );
}
