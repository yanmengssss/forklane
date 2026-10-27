import {
  CHAT_AGENT_LABELS,
  CHAT_ROLE_DELIVERABLE_LABELS,
} from "../enum/assistant";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "../../../components/ui/accordion";
import { Card } from "../../../components/ui/card";

// DeliverableCard presents a validated role artifact in expandable sections.
export function DeliverableCard({
  role,
  value,
  mediaSubmitted = false,
}: {
  role?: string;
  value: Record<string, unknown>;
  mediaSubmitted?: boolean;
}) {
  const sections = Object.entries(value).filter(
    ([key]) =>
      !["reply", "sourceRevisionId", "assumptions", "issues"].includes(key),
  );
  const labels = CHAT_ROLE_DELIVERABLE_LABELS[role || ""] || {};
  const issues = Array.isArray(value.issues)
    ? value.issues.map(String).filter((issue) => !mediaSubmitted || !/任务未提交|无法提交|无可用生图提交能力/.test(issue))
    : [];
  return (
    <Card className="deliverable-card gap-1 p-3">
      <strong>{`${CHAT_AGENT_LABELS[role || ""] || "创作"}交付物`}</strong>
      <Accordion type="multiple">
        {sections.map(([key, content]) => (
          <AccordionItem key={key} value={key}>
            <AccordionTrigger>{labels[key] || key}</AccordionTrigger>
            <AccordionContent>
              <pre className="overflow-x-auto whitespace-pre-wrap">
                {JSON.stringify(content, null, 2)}
              </pre>
            </AccordionContent>
          </AccordionItem>
        ))}
      </Accordion>
      {issues.length > 0 && (
        <p>待解决：{issues.join("；")}</p>
      )}
    </Card>
  );
}
