import { useEffect, useState } from "react";
import { CircleAlert, LoaderCircle, RotateCcw, Square, CheckCircle2 } from "lucide-react";
import { Button } from "../../../components/ui";
import { Badge } from "../../../components/ui/badge";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "../../../components/ui/sheet";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { cancelChatRun, listChatJobs, retryChatRun } from "../api/chat";
import { JOB_STATUS, JOB_STATUS_LABEL, MEDIA_TASK_KIND, TERMINAL_JOB_STATUSES } from "../enum/jobs";
import type { ChatJob } from "../types/api";
import type { Project } from "../types/project";
import { isLongTaskJob, mediaFileUrl, taskTitle } from "../utils/taskPresentation";

// TaskCenterSheet tracks creative jobs and actions in a persistent side drawer.
export function TaskCenterSheet({ project, open, onOpenChange }: {
  project: Project;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [jobs, setJobs] = useState<ChatJob[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [actionId, setActionId] = useState<string | null>(null);

  useEffect(() => {
    if (!open || !project.revisionId) return;
    let active = true;
    // RefreshJobs reads durable task states while the drawer is open.
    async function refreshJobs() {
      try {
        const items = await listChatJobs(project.id);
        if (active) setJobs(items.filter(isLongTaskJob));
      } catch (error) {
        if (active) message.error(errorMessage(error));
      } finally {
        if (active) setLoading(false);
      }
    }
    setJobs([]);
    setSelectedId(null);
    setLoading(true);
    void refreshJobs();
    const timer = window.setInterval(refreshJobs, 3000);
    return () => { active = false; window.clearInterval(timer); };
  }, [open, project.id, project.revisionId]);

  // ChangeTask requests a supported state transition and refreshes the list.
  async function changeTask(job: ChatJob, action: "stop" | "retry") {
    setActionId(job.id);
    try {
      const changed = action === "stop"
        ? await cancelChatRun(project.id, job.id)
        : await retryChatRun(project.id, job.id);
      setJobs((current) => current.map((item) => item.id === job.id ? changed : item));
      message.success(action === "stop" ? "已停止任务" : "任务已重新排队");
    } catch (error) { message.error(errorMessage(error)); }
    finally { setActionId(null); }
  }

  const groups = [
    { title: "进行中", items: jobs.filter((job) => !TERMINAL_JOB_STATUSES.includes(job.status)) },
    { title: "失败", items: jobs.filter((job) => job.status === JOB_STATUS.FAILED) },
    { title: "已取消", items: jobs.filter((job) => job.status === JOB_STATUS.CANCELLED) },
    { title: "已完成", items: jobs.filter((job) => job.status === JOB_STATUS.SUCCEEDED) },
  ];

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="border-l border-[#6674aa66] bg-[#111a32] text-[#f4f2ff]">
        <div className="shrink-0 border-b border-[#6674aa44] pb-4 pr-10">
          <SheetTitle className="text-lg font-semibold">任务中心</SheetTitle>
          <SheetDescription className="mt-1 text-sm text-[#aab8d4]">{project.title} · 创作、图片和视频任务</SheetDescription>
        </div>
        <div className="min-h-0 flex-1 space-y-5 overflow-y-auto pt-4">
          {loading && <p role="status" className="text-sm text-[#aab8d4]">正在读取任务…</p>}
          {!loading && !jobs.length && <p className="rounded-lg bg-[#17213d] p-4 text-sm text-[#aab8d4]">当前作品暂无媒体任务。</p>}
          {groups.map((group) => group.items.length > 0 && (
            <section key={group.title} aria-label={group.title}>
              <h3 className="mb-2 text-xs font-semibold text-[#aab8d4]">{group.title} · {group.items.length}</h3>
              <div className="space-y-2">
                {group.items.map((job) => (
                  <div key={job.id} className="rounded-lg border border-[#6674aa44] bg-[#17213d] p-3">
                    <div className="flex items-start gap-2">
                      <Button variant="ghost" className="h-auto min-w-0 flex-1 justify-start whitespace-normal p-0 text-left" onClick={() => setSelectedId(selectedId === job.id ? null : job.id)} aria-expanded={selectedId === job.id}>
                        <span className="min-w-0"><span className="block line-clamp-2 text-sm font-medium">{taskTitle(job)}</span><span className="mt-1 block text-xs text-[#aab8d4]">{new Date(job.createdAt).toLocaleString("zh-CN")}</span></span>
                      </Button>
                      {job.status === JOB_STATUS.FAILED ? <CircleAlert size={16} className="shrink-0 text-[#ffbabd]" /> : job.status === JOB_STATUS.SUCCEEDED ? <CheckCircle2 size={16} className="shrink-0 text-emerald-300" /> : <LoaderCircle size={16} className="shrink-0 text-[#aab8d4]" />}
                    </div>
                    <div className="mt-2 flex items-center gap-2">
                      <Badge variant="secondary">{JOB_STATUS_LABEL[job.status as keyof typeof JOB_STATUS_LABEL] || job.status}</Badge>
                      {job.kind === MEDIA_TASK_KIND.IMAGE && job.result?.simulated && <Badge variant="outline">模拟测试图</Badge>}
                      {job.kind === MEDIA_TASK_KIND.VIDEO && (job.result?.usesSimulatedImages || job.result?.simulated) && <Badge variant="outline">使用模拟图片</Badge>}
                      {!TERMINAL_JOB_STATUSES.includes(job.status) && <Button variant="ghost" size="sm" disabled={actionId === job.id} onClick={() => void changeTask(job, "stop")}><Square size={12} /> 停止</Button>}
                      {(job.status === JOB_STATUS.FAILED || job.status === JOB_STATUS.CANCELLED) && <Button variant="ghost" size="sm" disabled={actionId === job.id} onClick={() => void changeTask(job, "retry")}><RotateCcw size={13} /> 重试</Button>}
                    </div>
                    {job.status === JOB_STATUS.SUCCEEDED && job.kind === MEDIA_TASK_KIND.IMAGE && (
                      <img
                        src={mediaFileUrl(project.id, job.id)}
                        alt={job.input?.assetId || "已生成图片"}
                        className="mt-3 aspect-video w-full rounded-md bg-[#0b1225] object-contain"
                      />
                    )}
                    {job.status === JOB_STATUS.SUCCEEDED && job.kind === MEDIA_TASK_KIND.VIDEO && (
                      <video
                        src={mediaFileUrl(project.id, job.id)}
                        controls
                        preload="metadata"
                        aria-label={job.input?.assetId || "已生成视频"}
                        className="mt-3 aspect-video w-full rounded-md bg-black"
                      />
                    )}
                    {selectedId === job.id && <div className="mt-3 border-t border-[#6674aa44] pt-3">
                      <p className="text-xs text-[#aab8d4]">任务 ID：{job.id}</p>
                      {job.input?.nodeId && <p className="mt-1 text-xs text-[#aab8d4]">剧情节点：{job.input.nodeId}</p>}
                      {job.status === JOB_STATUS.FAILED && <p className="mt-2 break-words text-xs text-[#ffbabd]">{job.error || "任务失败"}</p>}
                      {job.status === JOB_STATUS.SUCCEEDED && <Button asChild variant="secondary" size="sm" className="mt-2"><a href={mediaFileUrl(project.id, job.id)} target="_blank" rel="noopener noreferrer">打开媒体文件</a></Button>}
                    </div>}
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      </SheetContent>
    </Sheet>
  );
}
