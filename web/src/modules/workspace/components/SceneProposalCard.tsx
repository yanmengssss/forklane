import { useState } from "react";
import { Button } from "../../../components/ui";
import { Card } from "../../../components/ui/card";
import type { Project } from "../types/project";
import type { SceneProposal } from "../types/api";

// SceneProposalCard previews a selected scene change and lets the user apply it once.
export function SceneProposalCard({
  proposal,
  project,
  busy,
  onApply,
}: {
  proposal: SceneProposal;
  project: Project;
  busy: boolean;
  onApply: (proposal: SceneProposal) => Promise<boolean>;
}) {
  const [applying, setApplying] = useState(false);
  const [applied, setApplied] = useState(false);
  const scene = project.story[proposal.nodeId];
  const current = proposal.baseRevisionId === project.revisionId;
  if (!scene) return null;

  // Apply requests a versioned project change and records success in this card.
  async function apply() {
    setApplying(true);
    try {
      if (await onApply(proposal)) setApplied(true);
    } finally {
      setApplying(false);
    }
  }

  return (
    <Card
      className="proposal-card gap-0 p-0"
      role="region"
      aria-label="画布修改建议"
    >
      <div className="proposal-heading">
        画布修改建议 <span>{scene.title}</span>
      </div>
      <div className="proposal-fields">
        {proposal.title !== undefined && (
          <div>
            <strong>标题</strong>
            <p>{proposal.title}</p>
          </div>
        )}
        {proposal.lines !== undefined && (
          <div>
            <strong>台词</strong>
            {proposal.lines.length ? (
              <ul>
                {proposal.lines.map((line, index) => (
                  <li key={index}>{line}</li>
                ))}
              </ul>
            ) : (
              <p>清空台词</p>
            )}
          </div>
        )}
        {!!proposal.choiceTexts?.length && (
          <div>
            <strong>选项文案</strong>
            <ul>
              {proposal.choiceTexts.map((choice) => (
                <li key={choice.id}>{choice.text}</li>
              ))}
            </ul>
          </div>
        )}
      </div>
      <div className="proposal-footer">
        <small>
          {applied
            ? "已应用，可在画布撤销"
            : current
              ? "应用后写入作品新版本"
              : "作品版本已变化，请重新生成建议"}
        </small>
        <Button
          variant="primary"
          disabled={busy || applying || applied || !current}
          onClick={apply}
        >
          应用到画布
        </Button>
      </div>
    </Card>
  );
}
