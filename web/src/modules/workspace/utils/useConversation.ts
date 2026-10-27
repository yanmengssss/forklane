import { useEffect, useRef, useState } from "react";
import { message } from "../../../components/message";
import {
  createConversation,
  getMessages,
  sendChatMessage,
  getRun,
  getRunProgress,
  cancelChatRun,
  watchRunProgress,
  listConversations,
  listChatJobs,
} from "../api/chat";
import { JOB_STATUS, TERMINAL_JOB_STATUSES } from "../enum/jobs";
import { CREATIVE_SCOPE, CREATIVE_TASK } from "../enum/assistant";
import type { Project, Scene } from "../types/project";
import type { ChatJob, ChatMessage, RunProgress } from "../types/api";
import { errorMessage } from "../../../utils/request";
import { restoreConversationView } from "./restoreConversationView";
import { storyboardRequest, videoRequest } from "./storyboardRequest";
// UseConversation restores project chat and polls asynchronous responses safely.
export function useConversation(
  project: Project,
  selected: string | null,
  scene?: Scene,
  onStoryApplied?: (revisionId: string, notify?: boolean) => Promise<void>,
  onRestoreMessage?: (conversationId: string, messageId: string) => Promise<boolean>,
  onBeforeSend?: () => Promise<boolean>,
) {
  const [draft, setDraft] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [jobs, setJobs] = useState<Record<string, ChatJob>>({});
  const [progress, setProgress] = useState<Record<string, RunProgress>>({});
  const [busy, setBusy] = useState(false);
  const [activeRunId, setActiveRunId] = useState<string | null>(null);
  const [stopping, setStopping] = useState(false);
  const conversation = useRef<string | null>(null);
  const generation = useRef(0);
  const running = useRef(false);
  const retry = useRef<{ signature: string; key: string } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const stream = useRef<EventSource | null>(null);
  const stoppedRuns = useRef(new Set<string>());
  // WatchProgress updates the active request directly from the worker's event stream.
  function watchProgress(runId: string, epoch: number) {
    stream.current?.close();
    stream.current = watchRunProgress(project.id, runId, (value) => {
      if (epoch === generation.current && !stoppedRuns.current.has(runId))
        setProgress((current) => ({ ...current, [runId]: value }));
    });
  }
  // Poll refreshes messages until the worker reaches a terminal state.
  async function poll(runId: string, epoch: number) {
    try {
      if (!conversation.current) return;
      const [job, items, steps] = await Promise.all([
        getRun(project.id, runId),
        getMessages(project.id, conversation.current),
        getRunProgress(project.id, runId),
      ]);
      if (epoch !== generation.current || stoppedRuns.current.has(runId)) return;
      setMessages(items || []);
      setJobs((current) => ({ ...current, [job.id]: job }));
      setProgress((current) => ({ ...current, [job.id]: steps }));
      if (job.status === JOB_STATUS.SUCCEEDED && job.result?.appliedRevisionId)
        await onStoryApplied?.(job.result.appliedRevisionId);
      if (TERMINAL_JOB_STATUSES.includes(job.status)) {
        stream.current?.close();
        running.current = false;
        setBusy(false);
        setActiveRunId(null);
        setStopping(false);
        if (job.status === JOB_STATUS.FAILED)
          message.warning("对话任务未完成，可重新发送消息。");
      } else timer.current = setTimeout(() => poll(runId, epoch), 800);
    } catch (error) {
      if (epoch !== generation.current || stoppedRuns.current.has(runId)) return;
      running.current = false;
      setBusy(false);
      message.error(errorMessage(error));
    }
  }

  useEffect(() => {
    const epoch = ++generation.current;
    setMessages([]);
    setJobs({});
    setProgress({});
    stream.current?.close();
    stoppedRuns.current.clear();
    setDraft("");
    setBusy(false);
    setActiveRunId(null);
    setStopping(false);
    running.current = false;
    conversation.current = null;
    retry.current = null;
    // Restore reads conversation history and a pending run directly from the server.
    async function restore() {
      if (!project.revisionId) return;
      try {
        const [conversations, jobs] = await Promise.all([
          listConversations(project.id),
          listChatJobs(project.id),
        ]);
        if (epoch !== generation.current || !conversations[0]) return;
        conversation.current = conversations[0].id;
        const items = await getMessages(project.id, conversation.current);
        if (epoch !== generation.current) return;
        setMessages(items || []);
        setJobs(Object.fromEntries(jobs.map((job) => [job.id, job])));
        const history = jobs
          .filter(
            (job) =>
              job.conversationId === conversation.current &&
              job.kind === "chat",
          )
          .slice(0, 20);
        const milestones = await Promise.allSettled(
          history.map((job) => getRunProgress(project.id, job.id)),
        );
        if (epoch !== generation.current) return;
        setProgress(
          Object.fromEntries(
            milestones.flatMap((result, index) =>
              result.status === "fulfilled"
                ? [[history[index].id, result.value]]
                : [],
            ),
          ),
        );
        const appliedRevision = jobs.find((job) => job.result?.appliedRevisionId)
          ?.result?.appliedRevisionId;
        if (appliedRevision && appliedRevision !== project.revisionId)
          await onStoryApplied?.(appliedRevision, false);
        const job = jobs.find(
          (item) =>
            item.conversationId === conversation.current &&
            item.kind === "chat",
        );
        if (job && !TERMINAL_JOB_STATUSES.includes(job.status)) {
          running.current = true;
          setBusy(true);
          setActiveRunId(job.id);
          watchProgress(job.id, epoch);
          poll(job.id, epoch);
        }
      } catch (error) {
        if (epoch === generation.current) message.error(errorMessage(error));
      }
    }
    restore();
    return () => {
      generation.current++;
      if (timer.current) clearTimeout(timer.current);
      stream.current?.close();
    };
  }, [project.id]);

  // SubmitContent sends either the edited composer text or a scoped storyboard command.
  async function submitContent(content: string, task?: string) {
    if (!content || running.current) return;
    if (!project.revisionId) return message.info("请先创建作品");
    if (onBeforeSend && !(await onBeforeSend())) {
      message.info("画布尚未保存，请稍后重试发送");
      return;
    }
    running.current = true;
    setBusy(true);
    const epoch = generation.current;
    const body = {
      content,
      context: { scope: selected ? CREATIVE_SCOPE.NODE : CREATIVE_SCOPE.ALL, nodeId: selected || "", title: scene?.title || project.title, ...(task ? { task } : {}) },
    };
    const signature = JSON.stringify(body);
    if (retry.current?.signature !== signature)
      retry.current = { signature, key: crypto.randomUUID() };
    try {
      if (!conversation.current) {
        const created = await createConversation(project.id);
        if (epoch !== generation.current) return;
        conversation.current = created.id;
      }
      const result = await sendChatMessage(
        project.id,
        conversation.current!,
        body,
        retry.current!.key,
      );
      if (epoch !== generation.current) return;
      if (!task) setDraft((current) => (current.trim() === content ? "" : current));
      retry.current = null;
      setMessages((current) =>
        current.some((item) => item.id === result.message.id)
          ? current
          : [...current, result.message],
      );
      setProgress((current) => ({
        ...current,
        [result.runId]: {
          status: JOB_STATUS.QUEUED,
          startedAt: new Date().toISOString(),
          items: [],
        },
      }));
      setActiveRunId(result.runId);
      watchProgress(result.runId, epoch);
      poll(result.runId, epoch);
    } catch (error) {
      if (epoch !== generation.current) return;
      running.current = false;
      setBusy(false);
      message.error(`${errorMessage(error)}；输入已保留，可重试。`);
    }
  }
  // StopRun cancels the active task and keeps any text already streamed to the conversation.
  async function stopRun() {
    const id = activeRunId;
    if (!id || stopping) return;
    setStopping(true);
    try {
      const job = await cancelChatRun(project.id, id);
      stoppedRuns.current.add(id);
      const steps = await getRunProgress(project.id, id).catch(() => null);
      if (timer.current) clearTimeout(timer.current);
      stream.current?.close();
      setJobs((current) => ({ ...current, [id]: job }));
      setProgress((current) => ({
        ...current,
        [id]: steps || {
          ...(current[id] || { startedAt: new Date().toISOString(), items: [] }),
          status: JOB_STATUS.CANCELLED,
          endedAt: new Date().toISOString(),
        },
      }));
      running.current = false;
      setBusy(false);
      setActiveRunId(null);
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setStopping(false);
    }
  }

  // NewConversation creates a new server conversation while preserving history.
  async function newConversation() {
    if (running.current) return;
    try {
      const created = await createConversation(project.id);
      conversation.current = created.id;
      retry.current = null;
      setMessages([]);
      setProgress({});
      stream.current?.close();
    } catch (error) {
      message.error(errorMessage(error));
    }
  }
  // RestoreMessage reloads the visible transcript after restoring a message's pre-run checkpoint.
  async function restoreMessage(messageId: string) {
    const cid = conversation.current;
    if (!cid || running.current || !onRestoreMessage) return false;
    const original = messages.find((item) => item.id === messageId)?.content || "";
    const epoch = ++generation.current;
    stream.current?.close();
    retry.current = null;
    try {
      const restored = await restoreConversationView(project.id, cid, messageId, onRestoreMessage);
      if (!restored) return false;
      if (epoch !== generation.current) return false;
      setMessages(restored.messages || []);
      setJobs(restored.jobs);
      setProgress({});
      setDraft(original);
      return true;
    } catch (error) {
      message.error(errorMessage(error));
      return false;
    }
  }
  return {
    draft,
    setDraft,
    messages,
    jobs,
    progress,
    busy,
    activeRunId,
    stopping,
    submitContent,
    generateStoryboards: () => submitContent(storyboardRequest(selected, scene?.title), CREATIVE_TASK.STORYBOARD),
    generateAssets: () => submitContent(selected ? `为当前片段「${scene?.title || selected}」所需的可复用人物、场景和物品生成图片资产与提示词。` : "为当前作品生成可复用的人物、场景和物品图片资产与提示词。", CREATIVE_TASK.ASSETS),
    generateVideos: () => submitContent(videoRequest(selected, scene?.title), CREATIVE_TASK.VIDEO),
    stopRun,
    newConversation,
    restoreMessage,
  };
}
