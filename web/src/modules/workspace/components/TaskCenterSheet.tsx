import { useEffect, useState } from "react";
import { RotateCcw, Square, CheckCircle2, Image as ImageIcon, Film } from "lucide-react";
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
    let timer: number | undefined;
    let failureNotified = false;
    // RefreshJobs reads durable task states while the drawer is open.
    async function refreshJobs() {
      try {
        const items = await listChatJobs(project.id);
        if (active) setJobs(items.filter(isLongTaskJob));
      } catch (error) {
        if (active && !failureNotified) {
          failureNotified = true;
          message.warning(`任务列表暂时无法刷新，正在自动重试：${errorMessage(error)}`);
        }
      } finally {
        if (active) {
          setLoading(false);
          timer = window.setTimeout(() => { void refreshJobs(); }, 5000);
        }
      }
    }
    setJobs([]);
    setSelectedId(null);
    setLoading(true);
    void refreshJobs();
    return () => { active = false; window.clearTimeout(timer); };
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
      <SheetContent className="border-l border-border bg-card text-foreground">
        <div className="shrink-0 border-b border-border pb-4 pr-10">
          <SheetTitle className="text-lg font-semibold">任务中心</SheetTitle>
          <SheetDescription className="mt-1 text-sm text-muted-foreground">{project.title} · 创作、图片和视频任务</SheetDescription>
        </div>
        <div className="min-h-0 flex-1 space-y-5 overflow-y-auto pt-4">
          {loading && <p role="status" className="text-sm text-muted-foreground">正在读取任务…</p>}
          {!loading && !jobs.length && <p className="rounded-lg bg-card p-4 text-sm text-muted-foreground">当前作品暂无媒体任务。</p>}
          {groups.map((group) => group.items.length > 0 && (
            <section key={group.title} aria-label={group.title}>
              <h3 className="mb-2 text-xs font-semibold text-muted-foreground">{group.title} · {group.items.length}</h3>
              <div className="space-y-2">
                {group.items.map((job) => (
                  <div key={job.id} className="rounded-lg border border-border bg-card p-3">
                    <div className="flex items-center gap-3">
                      <Button type="button" variant="ghost" className="h-auto min-w-0 flex-1 !justify-start gap-3 !rounded-none !bg-transparent !p-0 text-left hover:!bg-transparent focus-visible:!bg-transparent focus-visible:ring-2" onClick={() => setSelectedId(selectedId === job.id ? null : job.id)} aria-expanded={selectedId === job.id}>
                        {job.kind === MEDIA_TASK_KIND.IMAGE && (job.status === JOB_STATUS.SUCCEEDED ? <img src={mediaFileUrl(project.id, job)} alt="" className="size-11 shrink-0 rounded-md bg-background object-cover" /> : <span className="flex size-11 shrink-0 items-center justify-center rounded-md bg-background"><ImageIcon size={18} /></span>)}
                        {job.kind === MEDIA_TASK_KIND.VIDEO && (job.status === JOB_STATUS.SUCCEEDED && job.input?.imageJobIds?.[0] ? <span className="relative size-11 shrink-0 overflow-hidden rounded-md bg-black"><img src={mediaFileUrl(project.id, job.input.imageJobIds[0])} alt="" className="size-full object-cover" /><Film size={14} className="absolute bottom-0.5 right-0.5 rounded bg-black/80 p-0.5 text-white" /></span> : <span className="flex size-11 shrink-0 items-center justify-center rounded-md bg-background"><Film size={18} /></span>)}
                        <span className="min-w-0 flex-1"><span className="block truncate text-sm font-medium">{taskTitle(job)}</span><span className="mt-1 flex items-center gap-2 text-xs text-muted-foreground"><time>{new Date(job.createdAt).toLocaleString("zh-CN")}</time><span aria-hidden="true">·</span><span>{JOB_STATUS_LABEL[job.status as keyof typeof JOB_STATUS_LABEL] || job.status}</span></span></span>
                      </Button>
                      {(job.status === JOB_STATUS.FAILED || job.status === JOB_STATUS.CANCELLED) ? <Button type="button" variant="ghost" size="sm" className="shrink-0 px-2" disabled={actionId === job.id} onClick={() => void changeTask(job, "retry")}><RotateCcw size={13} /> 重试</Button> : !TERMINAL_JOB_STATUSES.includes(job.status) ? <Button type="button" variant="ghost" size="sm" className="shrink-0 px-2" disabled={actionId === job.id} onClick={() => void changeTask(job, "stop")}><Square size={12} /> 停止</Button> : <CheckCircle2 size={16} className="shrink-0 text-emerald-300" />}
                    </div>
                    {(job.kind === MEDIA_TASK_KIND.IMAGE && job.result?.simulated || job.kind === MEDIA_TASK_KIND.VIDEO && (job.result?.usesSimulatedImages || job.result?.simulated)) && <div className="mt-1.5 flex items-center gap-2 pl-14">
                      {job.kind === MEDIA_TASK_KIND.IMAGE && job.result?.simulated && <Badge variant="outline">模拟测试图</Badge>}
                      {job.kind === MEDIA_TASK_KIND.VIDEO && (job.result?.usesSimulatedImages || job.result?.simulated) && <Badge variant="outline">使用模拟图片</Badge>}
                    </div>}
                    {selectedId === job.id && <div className="mt-3 border-t border-border pt-3">
                      <p className="text-xs text-muted-foreground">任务 ID：{job.id}</p>
                      {job.input?.nodeId && <p className="mt-1 text-xs text-muted-foreground">剧情节点：{job.input.nodeId}</p>}
                      {job.status === JOB_STATUS.FAILED && <p className="mt-2 break-words text-xs text-[#ffbabd]">{job.error || "任务失败"}</p>}
                      {job.status === JOB_STATUS.SUCCEEDED && <Button asChild variant="secondary" size="sm" className="mt-2"><a href={mediaFileUrl(project.id, job)} target="_blank" rel="noopener noreferrer">打开媒体文件</a></Button>}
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
