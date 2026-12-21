import { useEffect, useState } from "react";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { listDeliverables, listProjectEvents } from "../api/creative";
import type { CreativeDeliverable, ProjectEvent } from "../types/creative";

// UseCreativeData refreshes independent project documents and an incremental change log.
export function useCreativeData(projectId: string, revisionId?: string) {
  const [deliverables, setDeliverables] = useState<CreativeDeliverable[]>([]);
  const [events, setEvents] = useState<ProjectEvent[]>([]);
  useEffect(() => {
    setDeliverables([]);
    setEvents([]);
    if (!revisionId) return;
    let active = true;
    let cursor = 0;
    let timer: ReturnType<typeof setTimeout>;
    let notified = false;
    // Refresh reads creative records and catches up bounded pages of durable events.
    async function refresh() {
      try {
        const documents = await listDeliverables(projectId);
        if (!active) return;
        setDeliverables(documents);
        for (let pageNumber = 0; pageNumber < 4; pageNumber++) {
          const page = await listProjectEvents(projectId, cursor);
          if (!active) return;
          cursor = page.nextCursor;
          setEvents((current) => [...current, ...page.items].slice(-80));
          if (!page.hasMore) break;
        }
        notified = false;
      } catch (error) {
        if (active && !notified) { message.warning(`创作资料暂时无法刷新：${errorMessage(error)}`); notified = true; }
      } finally { if (active) timer = setTimeout(refresh, 5000); }
    }
    void refresh();
    return () => { active = false; clearTimeout(timer); };
  }, [projectId, revisionId]);
  return { deliverables, events };
}
