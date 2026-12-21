import { useEffect } from "react";
import type { Project } from "../types/project";
import type { ProjectSummary } from "../types/api";
import { listProjects, getProject } from "../api/projects";
import { errorMessage } from "../../../utils/request";
import { message } from "../../../components/message";

type Context = {
  latest: () => Project;
  list: (items: ProjectSummary[]) => void;
  adopt: (project: Project) => void;
  finish: () => void;
};

// UseProjectStartup opens the latest saved project when the workspace first mounts.
export function useProjectStartup(context: Context) {
  useEffect(() => {
    let cancelled = false;
    // Boot restores the account's latest project without replacing a newly opened workspace.
    async function boot() {
      try {
        const found = await listProjects();
        if (cancelled) return;
        context.list(found);
        if (found[0] && context.latest().id === "local") {
          const next = await getProject(found[0].id);
          if (!cancelled && context.latest().id === "local") context.adopt(next);
        }
      } catch (error) {
        if (!cancelled) message.error(errorMessage(error));
      } finally { if (!cancelled) context.finish(); }
    }
    void boot();
    return () => { cancelled = true; };
  }, []);
}
