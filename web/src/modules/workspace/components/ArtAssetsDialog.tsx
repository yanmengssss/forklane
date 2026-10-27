import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { Button } from "../../../components/ui";
import { Card } from "../../../components/ui/card";
import { Badge } from "../../../components/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "../../../components/ui/dialog";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { listChatJobs } from "../api/chat";
import type { ChatJob } from "../types/api";
import type { Project } from "../types/project";
import { currentAssetImages } from "../utils/projectMedia";
import { mediaFileUrl } from "../utils/taskPresentation";
import { SavedPosterCard } from "./SavedPosterCard";

// ArtAssetsDialog displays the art records and images already saved in this project.
export function ArtAssetsDialog({
  project,
  open,
  onOpenChange,
}: {
  project: Project;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [jobs, setJobs] = useState<ChatJob[]>([]);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!open || !project.revisionId) return;
    let active = true;
    // Refresh loads current project artifacts without changing their saved versions.
    async function refresh() {
      try {
        const items = await listChatJobs(project.id);
        if (active) setJobs(items);
      } catch (error) {
        if (active) message.error(errorMessage(error));
      } finally {
        if (active) setLoading(false);
      }
    }
    setJobs([]);
    setLoading(true);
    refresh();
    const timer = window.setInterval(refresh, 5000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [open, project.id, project.revisionId]);

  const images = currentAssetImages(project.revisionId, jobs);
  const posters = Object.entries(project.story).filter(([, scene]) => !!scene.poster);
  const hasAssets = images.length > 0 || posters.length > 0;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[88vh] w-[min(96vw,1050px)] max-w-none overflow-y-auto border-[#6674aa66] bg-[#111a32] text-[#f4f2ff] sm:max-w-none">
        <DialogHeader>
          <DialogTitle>美术资产 · {project.title}</DialogTitle>
          <p className="text-sm text-[#aab8d4]">镜头图片 {images.filter((job) => !!job.input?.shotId).length} 张 · 共用参考图 {images.filter((job) => !job.input?.shotId).length} 张 · 上传封面 {posters.length} 张</p>
        </DialogHeader>
        <div className="flex justify-end">
          <Button
            type="button"
            variant="ghost"
            aria-label="刷新美术资产"
            onClick={() => {
              setLoading(true);
              listChatJobs(project.id)
                .then(setJobs)
                .catch((error) => message.error(errorMessage(error)))
                .finally(() => setLoading(false));
            }}
          >
            <RefreshCw size={14} /> 刷新
          </Button>
        </div>
        {loading && <p role="status">正在读取资产…</p>}
        {!hasAssets && !loading && (
          <Card className="border-[#6674aa66] bg-[#17213d] p-4">
            当前作品暂无美术资产。
          </Card>
        )}
        {(images.length > 0 || posters.length > 0) && <section aria-label="美术图片">
          <h3 className="mb-3 font-semibold">图片</h3>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {posters.map(([id, scene]) => (
              <SavedPosterCard key={id} title={scene.title} imageKey={scene.poster!} />
            ))}
            {images.map((job) => (
              <Card key={job.id} className="min-w-0 overflow-hidden border-[#6674aa66] bg-[#17213d] p-2">
                <img src={mediaFileUrl(project.id, job.id)} alt={job.input?.assetId || "图片"} className="aspect-video w-full rounded-md object-cover" />
                {job.result?.simulated && <Badge variant="outline" className="m-2">模拟测试图</Badge>}
                <p className="line-clamp-2 p-2 text-xs text-[#c9d4eb]">{job.input?.nodeId && job.input?.shotId ? `${project.story[job.input.nodeId]?.title || job.input.nodeId} · 镜头 ${job.input.shotId}` : `共用参考 · ${job.input?.assetId || "图片"}`}</p>
              </Card>
            ))}
          </div>
        </section>}
      </DialogContent>
    </Dialog>
  );
}
