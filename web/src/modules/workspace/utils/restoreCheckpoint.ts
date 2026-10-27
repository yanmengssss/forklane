import { restoreConversation } from "../api/chat";
import type { Project } from "../types/project";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";

const restoreKeys = new Map<string, string>();

// RestoreServerProject submits an idempotent checkpoint request and publishes its confirmed project.
export async function restoreServerProject(
  projectId: string, conversationId: string, messageId: string,
  publish: (project: Project) => void,
) {
  const target = `${projectId}:${conversationId}:${messageId}`;
  const key = restoreKeys.get(target) || crypto.randomUUID();
  restoreKeys.set(target, key);
  try {
    const restored = await restoreConversation(projectId, conversationId, messageId, key);
    publish(restored);
    restoreKeys.delete(target);
    message.success("已恢复到这条消息发送前的状态");
    return true;
  } catch (error) {
    message.error(errorMessage(error));
    return false;
  }
}
