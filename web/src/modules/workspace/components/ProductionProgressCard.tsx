import { CheckCircle2, Circle, CircleDot, Copy, ExternalLink } from "lucide-react";
import { Button } from "../../../components/ui";
import { Progress } from "../../../components/ui/progress";
import { message } from "../../../components/message";
import { projectPlayUrl } from "../api/media";
import type { CreativeDeliverable } from "../types/creative";
import type { Project } from "../types/project";
import type { NodeMedia } from "../utils/projectMedia";
import { summarizeProduction } from "../utils/productionProgress";

type Props = {
  project: Project;
  deliverables: CreativeDeliverable[];
  mediaByNode?: Record<string, NodeMedia>;
  selectedNodeId?: string | null;
};

// ProductionProgressCard displays end-to-end creation progress and copies a tailored AI next-step prompt.
export function ProductionProgressCard({
  project,
  deliverables,
  mediaByNode,
  selectedNodeId,
}: Props) {
  const summary = summarizeProduction(project, deliverables, mediaByNode || {}, selectedNodeId);

  // CopyNextPrompt passes the current production step to an external MCP client.
  async function copyNextPrompt() {
    try {
      await navigator.clipboard.writeText(summary.nextAiPrompt);
      message.success("下一步指令已复制，可直接粘贴到 AI 客户端");
    } catch {
      message.error("无法自动复制，请手动复制作品 ID");
    }
  }

  return (
    <section aria-label="制作进度" className="production">
      <div className="flex items-center justify-between">
        <h2>制作进度</h2>
        <strong className="text-primary tabular-nums">{summary.percent}%</strong>
      </div>
      <Progress value={summary.percent} aria-label="制作进度" />
      <ul>
        {summary.stages.map((stage) => (
          <li key={stage.id}>
            {stage.state === "done" ? (
              <CheckCircle2 size={16} aria-label="已完成" className="text-[var(--success)]" />
            ) : stage.state === "active" ? (
              <CircleDot size={16} aria-label="进行中" className="text-primary" />
            ) : (
              <Circle size={16} aria-label="待开始" className="text-muted-foreground" />
            )}
            {stage.label}
            <span>{stage.detail}</span>
          </li>
        ))}
      </ul>
      {summary.percent !== 100 && (
        <p className="text-sm text-muted-foreground">{summary.nextHint}</p>
      )}
      <div className="flex flex-wrap gap-2">
        {summary.canPlay && project.revisionId && (
          <Button asChild className="flex-1">
            <a
              href={projectPlayUrl(project.id, project.revisionId)}
              target="_blank"
              rel="noopener noreferrer"
            >
              <ExternalLink size={15} />
              播放互动视频
            </a>
          </Button>
        )}
        <Button className="flex-1" onClick={copyNextPrompt} title="复制下一步给 AI 客户端">
          <Copy size={15} />
          复制下一步指令
        </Button>
      </div>
    </section>
  );
}
