import { useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "../../../components/ui";
import { Badge } from "../../../components/ui/badge";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "../../../components/ui/dialog";
import type { ShotImage } from "../utils/projectMedia";

// ShotGallery lists one node's saved storyboard images and opens each frame for inspection.
export function ShotGallery({ title, shots }: { title: string; shots: ShotImage[] }) {
  const [selected, setSelected] = useState<number | null>(null);
  const active = selected === null ? null : shots[selected];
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
