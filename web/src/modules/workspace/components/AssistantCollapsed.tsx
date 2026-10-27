import { ChevronLeft } from "lucide-react";
import { Button } from "../../../components/ui";

// AssistantCollapsed keeps the assistant available while its conversation is hidden.
export function AssistantCollapsed({ onExpand }: { onExpand: () => void }) {
  return (
    <aside className="assistant-dock is-collapsed" aria-label="星语已收起">
      <Button variant="ghost" aria-label="展开星语" title="展开星语" onClick={onExpand}>
        <ChevronLeft size={18} />
      </Button>
    </aside>
  );
}
