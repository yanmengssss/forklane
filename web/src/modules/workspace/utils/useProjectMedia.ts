import { useEffect, useState } from "react";
import { listChatJobs } from "../api/chat";
import type { ChatJob } from "../types/api";

// UseProjectMedia follows durable image and video jobs for canvas previews.
export function useProjectMedia(projectId: string, revisionId?: string) {
  const [jobs, setJobs] = useState<ChatJob[]>([]);
  useEffect(() => {
    if (!revisionId) return;
    let active = true;
    // Refresh reads the latest saved media states without changing project content.
    async function refresh() {
      try {
        const items = await listChatJobs(projectId);
        if (active) setJobs(items);
      } catch {
        if (active) setJobs([]);
      }
    }
    setJobs([]);
    void refresh();
    const timer = window.setInterval(refresh, 5000);
    return () => { active = false; window.clearInterval(timer); };
  }, [projectId, revisionId]);
  return jobs;
}
