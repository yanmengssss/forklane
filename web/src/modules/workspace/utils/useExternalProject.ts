import { useEffect, useRef } from "react";
import { message } from "../../../components/message";
import { getProject } from "../api/projects";
import { listProjectEvents } from "../api/creative";
import type { Project } from "../types/project";
import { externalSyncDecision } from "./externalSync";

type SyncContext = {
  latest: () => Project;
  acknowledged: () => Project | null;
  inFlight: () => boolean;
  pending: () => boolean;
  adopt: (project: Project) => void;
  block: () => void;
};

// UseExternalProject follows persisted changes without overwriting local edits or active saves.
export function useExternalProject(projectId: string, context: SyncContext) {
  const current = useRef(context);
  current.current = context;
  useEffect(() => {
    if (projectId === "local") return;
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    let cursor = Number(current.current.acknowledged()?.eventCursor || 0);
    let warnedRevision = "";
    // Poll adopts a changed server snapshot only after rechecking the live editor baseline.
    async function poll() {
      try {
        const start = current.current.acknowledged();
        if (!start || current.current.inFlight() || current.current.pending()) return;
        const events = await listProjectEvents(projectId, cursor);
        if (!active || !events.items.length) return;
        const incoming = await getProject(projectId);
        if (!active) return;
        const state = current.current;
        const base = state.acknowledged();
        if (!base || base.revisionId !== start.revisionId || base.layoutVersion !== start.layoutVersion) return;
        const decision = externalSyncDecision(state.latest(), base, incoming, state.inFlight(), state.pending());
        if (decision === "conflict") {
          state.block();
          if (warnedRevision !== incoming.revisionId) {
            warnedRevision = incoming.revisionId || "";
            message.warning("作品已在其他入口更新，本地编辑已保留；请保存为副本后重新打开原作品");
          }
        } else if (decision === "adopt" || decision === "unchanged") {
          cursor = Number(incoming.eventCursor || events.nextCursor);
          if (decision === "adopt") state.adopt(incoming);
        }
      } catch {
        // A temporary polling failure leaves the editor intact and retries on the next interval.
      } finally {
        if (active) timer = setTimeout(poll, 3000);
      }
    }
    void poll();
    return () => { active = false; clearTimeout(timer); };
  }, [projectId]);
}
