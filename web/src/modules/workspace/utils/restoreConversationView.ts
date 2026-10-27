import { getMessages, listChatJobs } from "../api/chat";
import { message } from "../../../components/message";

// RestoreConversationView applies a checkpoint and reloads the server's visible chat state.
export async function restoreConversationView(
  projectId: string,
  conversationId: string,
  messageId: string,
  restore: (conversationId: string, messageId: string) => Promise<boolean>,
) {
  if (!(await restore(conversationId, messageId))) return null;
  try {
    const [messages, jobs] = await Promise.all([
      getMessages(projectId, conversationId),
      listChatJobs(projectId),
    ]);
    return { messages, jobs: Object.fromEntries(jobs.map((job) => [job.id, job])) };
  } catch {
    message.warning("作品已恢复，对话列表未刷新，请重新打开页面");
    return { messages: [], jobs: {} };
  }
}
