import { useEffect, useState } from "react";
import { listProjectMedia } from "../api/media";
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
        const items = await listProjectMedia(projectId);
        if (active) setJobs(items);
      } catch {
        // Keep already loaded media visible during temporary connection failures.
      }
    }
    setJobs([]);
    void refresh();
    const timer = window.setInterval(refresh, 5000);
    return () => { active = false; window.clearInterval(timer); };
  }, [projectId, revisionId]);
  return jobs;
}
