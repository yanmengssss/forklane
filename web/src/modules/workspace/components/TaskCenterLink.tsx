import { ArrowUpRight } from "lucide-react";
import { Button } from "../../../components/ui";

// TaskCenterLink opens the media queue after an Agent has submitted its jobs.
export function TaskCenterLink({ count, onOpen }: { count: number; onOpen: () => void }) {
  return (
    <Button type="button" variant="ghost" className="mt-2 text-[#d2c7ff]" onClick={onOpen}>
      已提交 {count} 个独立媒体任务 · 查看任务中心
      <ArrowUpRight size={13} />
    </Button>
  );
}
