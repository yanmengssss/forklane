import { request } from "../../../utils/request";
import type { ChatJob, ChatMessage, RunProgress } from "../types/api";
import type { Project } from "../types/project";

// ListConversations returns this project's persisted conversations.
export async function listConversations(id: string) {
  return (
    await request.get<{ items: { id: string }[] }>(
      `/projects/${id}/conversations`,
    )
  ).items;
}

// ListChatJobs returns persisted jobs for conversation recovery.
export async function listChatJobs(id: string) {
  return (await request.get<{ items: ChatJob[] }>(`/projects/${id}/jobs`))
    .items;
}
// CreateConversation starts an isolated conversation for a persisted project.
export async function createConversation(id: string) {
  return (
    await request.post<{ conversation: { id: string } }>(
      `/projects/${id}/conversations`,
      {},
    )
  ).conversation;
}
// GetMessages loads persisted messages for the current conversation.
export async function getMessages(id: string, conversationId: string) {
  return (
    await request.get<{ items: ChatMessage[] }>(
      `/projects/${id}/conversations/${conversationId}/messages`,
    )
  ).items;
}

// RestoreConversation restores a project and its active chat to before a selected user message.
export async function restoreConversation(id: string, conversationId: string, messageId: string, key: string) {
  return (await request.post<{ project: Project }>(
    `/projects/${id}/conversations/${conversationId}/restorations`,
    { messageId },
    { headers: { "Idempotency-Key": key } },
  )).project;
}
// SendChatMessage submits an idempotent message to the configured agent worker.
export function sendChatMessage(
  id: string,
  conversationId: string,
  body: object,
  key: string,
) {
  return request.post<{ runId: string; message: ChatMessage }>(
    `/projects/${id}/conversations/${conversationId}/messages`,
    body,
    { headers: { "Idempotency-Key": key } },
  );
}
// GetRun reads the asynchronous agent job status.
export async function getRun(projectId: string, id: string) {
  return (
    await request.get<{ job: ChatJob }>(`/projects/${projectId}/jobs/${id}`)
  ).job;
}

// CancelChatRun stops an owned chat job and prevents its result from being committed.
export async function cancelChatRun(projectId: string, id: string) {
  return (
    await request.post<{ job: ChatJob }>(
      `/projects/${projectId}/jobs/${id}/cancellations`,
      {},
    )
  ).job;
}

// RetryChatRun requeues a failed or cancelled durable creative task.
export async function retryChatRun(projectId: string, id: string) {
  return (
    await request.post<{ job: ChatJob }>(
      `/projects/${projectId}/generation-runs/${id}/retries`,
      {},
    )
  ).job;
}

// GetRunProgress reads the worker's persisted milestones for one chat task.
export async function getRunProgress(projectId: string, id: string) {
  return request.get<RunProgress>(`/projects/${projectId}/jobs/${id}/progress`);
}

// WatchRunProgress receives incremental milestones over the authenticated same-origin event stream.
export function watchRunProgress(
  projectId: string,
  id: string,
  onProgress: (value: RunProgress) => void,
) {
  const base = import.meta.env?.VITE_API_BASE_URL || "/api/v1";
  const stream = new EventSource(
    `${base}/projects/${encodeURIComponent(projectId)}/jobs/${encodeURIComponent(id)}/progress/stream`,
  );
  stream.addEventListener("progress", (event) => {
    const value = JSON.parse((event as MessageEvent).data) as RunProgress;
    onProgress(value);
    if (["succeeded", "failed", "cancelled"].includes(value.status))
      stream.close();
  });
  stream.onerror = () => stream.close();
  return stream;
}
