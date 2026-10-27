import React, { useEffect, useRef, useState } from "react";
import {
  ArrowUp,
  ChevronRight,
  Plus,
  Square,
  RotateCcw,
} from "lucide-react";
import { Button } from "../../../components/ui";
import {
  CHAT_ROLE,
  CHAT_ROLE_LABEL,
  CHAT_SUGGESTIONS,
} from "../enum/assistant";
import { useConversation } from "../utils/useConversation";
import { ChatContent } from "./ChatContent";
import { SceneProposalCard } from "./SceneProposalCard";
import { DeliverableCard } from "./DeliverableCard";
import { RunProgress } from "./RunProgress";
import { RestoreMessageDialog } from "./RestoreMessageDialog";
import { AssistantComposer } from "./AssistantComposer";
import { AssistantCollapsed } from "./AssistantCollapsed";
import { TaskCenterLink } from "./TaskCenterLink";
import { JOB_STATUS } from "../enum/jobs";
import type { Project, Scene } from "../types/project";
import type { NodeMedia } from "../utils/projectMedia";
import type { SceneProposal } from "../types/api";

// AssistantPanel presents persisted chat with the configured backend agent.
export function AssistantPanel({
  scene,
  selected,
  project,
  onApplyProposal,
  onStoryApplied,
  onRestoreMessage,
  onBeforeSend,
  onOpenTaskCenter,
  mediaByNode,
}: {
  scene?: Scene;
  selected: string | null;
  project: Project;
  onApplyProposal: (proposal: SceneProposal) => Promise<boolean>;
  onStoryApplied: (revisionId: string) => Promise<void>;
  onRestoreMessage: (
    conversationId: string,
    messageId: string,
  ) => Promise<boolean>;
  onBeforeSend: () => Promise<boolean>;
  onOpenTaskCenter: () => void;
  mediaByNode: Record<string, NodeMedia>;
}) {
  const [collapsed, setCollapsed] = useState(
    () =>
      typeof window !== "undefined" &&
      window.matchMedia("(max-width: 760px)").matches,
  );
  const [restoreTarget, setRestoreTarget] = useState<string | null>(null);
  const [restoring, setRestoring] = useState(false);
  const {
    draft,
    setDraft,
    messages,
    jobs,
    progress,
    busy,
    activeRunId,
    stopping,
    submitContent,
    generateStoryboards,
    generateAssets,
    generateVideos,
    stopRun,
    newConversation,
    restoreMessage,
  } = useConversation(
    project,
    selected,
    scene,
    onStoryApplied,
    onRestoreMessage,
    onBeforeSend,
  );

  const canGenerateVideo = Object.keys(project.story).length > 0 && (selected
    ? (mediaByNode[selected]?.imageCount || 0) >= 2
    : Object.keys(project.story).every((id) => (mediaByNode[id]?.imageCount || 0) >= 2));

  // ConfirmRestore restores the selected message checkpoint and closes its dialog on success.
  async function confirmRestore() {
    if (!restoreTarget) return;
    setRestoring(true);
    if (await restoreMessage(restoreTarget)) setRestoreTarget(null);
    setRestoring(false);
  }
  const log = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const context = scene ? scene.title : "整个作品";
  const answeredRuns = new Set(
    messages
      .filter((item) => item.role === "assistant")
      .map((item) => item.runId),
  );
  // IsLongRun recognizes a completed Agent handoff to the media queue.
  function isLongRun(runId: string) {
    return !!jobs[runId]?.result?.mediaJobs?.length;
  }

  useEffect(() => {
    if (log.current)
      log.current.scrollTop = messages.length ? log.current.scrollHeight : 0;
  }, [messages, progress, collapsed]);

  // UseSuggestion fills the composer with an editable suggested request.
  function useSuggestion(text: string) {
    setDraft(text);
    input.current?.focus();
  }
  // HandleSubmit sends the edited text in the current canvas scope.
  function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void submitContent(draft.trim());
  }

  if (collapsed) return <AssistantCollapsed onExpand={() => setCollapsed(false)} />;

  return (
    <aside className="assistant-dock" aria-label="星语故事助手">
      <header className="assistant-header">
        <div className="assistant-heading">
          <div>
            <h2>星语</h2>
            <small>故事助手</small>
          </div>
        </div>
        <div className="assistant-header-actions">
          <Button
            variant="ghost"
            aria-label="新对话"
            title="新对话"
            disabled={busy || !messages.length}
            onClick={newConversation}
          >
            <Plus size={17} />
          </Button>
          <Button
            variant="ghost"
            aria-label="收起星语"
            title="收起星语"
            onClick={() => setCollapsed(true)}
          >
            <ChevronRight size={17} />
          </Button>
        </div>
      </header>
      <div
        className="assistant-log"
        ref={log}
        role="log"
        aria-label="对话消息"
        aria-live="polite"
      >
        {!messages.length && (
          <div className="assistant-welcome">
            <h3>想从哪里开始？</h3>
            <p>说出想创作的故事，剧情会生成到画布。</p>
            <div className="assistant-suggestions">
              {CHAT_SUGGESTIONS.map((text) => (
                <Button
                  key={text}
                  variant="ghost"
                  onClick={() => useSuggestion(text)}
                >
                  {text}
                  <ArrowUp size={13} />
                </Button>
              ))}
            </div>
          </div>
        )}
        {messages.map((item) => (
          <React.Fragment key={item.id}>
            <article className={`chat-message chat-message--${item.role}`}>
              <div className="chat-author">
                <span>{CHAT_ROLE_LABEL[item.role]}</span>
                {item.role === "user" && item.restorable && (
                  <Button
                    type="button"
                    variant="ghost"
                    className="chat-restore-button"
                    aria-label="回到这条消息之前"
                    disabled={busy || restoring}
                    onClick={() => setRestoreTarget(item.id)}
                  >
                    <RotateCcw size={12} /> 回到此处
                  </Button>
                )}
              </div>
              {item.context?.title && (
                <small className="chat-context">{item.context.title}</small>
              )}
              {item.role === "assistant" && progress[item.runId] && !isLongRun(item.runId) && (
                <RunProgress progress={progress[item.runId]} />
              )}
              {(item.role === "user" || !isLongRun(item.runId)) && <ChatContent content={item.content} />}
              {item.role === "assistant" && isLongRun(item.runId) && (
                <>
                  <p className="chat-empty-result">创作交付已完成，媒体任务已提交。可在任务中心查看状态并预览结果。</p>
                  <TaskCenterLink count={jobs[item.runId]?.result?.mediaJobs?.length || 0} onOpen={onOpenTaskCenter} />
                </>
              )}
              {item.role === "assistant" &&
                jobs[item.runId]?.result?.appliedRevisionId && (
                  <div className="story-result-card">
                    剧情已写入画布。可以检查分支，或继续在这里提出修改。
                  </div>
                )}
              {item.role === "assistant" &&
                jobs[item.runId]?.result?.proposal && (
                  <SceneProposalCard
                    proposal={jobs[item.runId].result!.proposal!}
                    project={project}
                    busy={busy}
                    onApply={onApplyProposal}
                  />
                )}
              {item.role === "assistant" &&
                jobs[item.runId]?.result?.deliverable && (
                  <DeliverableCard
                    role={jobs[item.runId].result!.roleSkill}
                    value={jobs[item.runId].result!.deliverable!}
                    mediaSubmitted={isLongRun(item.runId)}
                  />
                )}
            </article>
            {item.role === "user" &&
              progress[item.runId] &&
              !answeredRuns.has(item.runId) && (
                <article
                  className="chat-message chat-message--assistant"
                  aria-label={
                    progress[item.runId].status === JOB_STATUS.CANCELLED
                      ? "星语已停止"
                      : progress[item.runId].status === JOB_STATUS.FAILED
                        ? "星语回复失败"
                        : "星语正在回复"
                  }
                >
                  <div className="chat-author">{CHAT_ROLE_LABEL.assistant}</div>
                  <RunProgress progress={progress[item.runId]} />
                  {!isLongRun(item.runId) && progress[item.runId].draft && (
                    <ChatContent content={progress[item.runId].draft!} />
                  )}
                  {!isLongRun(item.runId) && !progress[item.runId].draft &&
                    progress[item.runId].status === JOB_STATUS.CANCELLED && (
                      <p className="chat-empty-result">这次没有生成回复。</p>
                    )}
                  {!isLongRun(item.runId) && activeRunId === item.runId && (
                    <Button
                      type="button"
                      variant="ghost"
                      className="chat-stop-button"
                      aria-label="停止生成"
                      disabled={stopping}
                      onClick={stopRun}
                    >
                      <Square size={12} fill="currentColor" />
                      {stopping ? "正在停止…" : "停止生成"}
                    </Button>
                  )}
                </article>
              )}
          </React.Fragment>
        ))}
      </div>
      <AssistantComposer
        sceneTitle={scene?.title}
        context={context}
        draft={draft}
        setDraft={setDraft}
        busy={busy}
        onSubmit={handleSubmit}
        onGenerate={generateStoryboards}
        onGenerateAssets={generateAssets}
        onGenerateVideo={generateVideos}
        canGenerate={Object.keys(project.story).length > 0}
        canGenerateVideo={canGenerateVideo}
        inputRef={input}
      />
      {restoreTarget && (
        <RestoreMessageDialog
          busy={restoring}
          onClose={() => setRestoreTarget(null)}
          onRestore={confirmRestore}
        />
      )}
    </aside>
  );
}
