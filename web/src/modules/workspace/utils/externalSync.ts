import type { Project } from "../types/project";
import { stableJSON } from "./projectData";
import { projectContent } from "./projectSubmission";

// ExternalSyncDecision protects unsaved content and layout before adopting an external revision.
export function externalSyncDecision(current: Project, base: Project, incoming: Project, inFlight: boolean, pending: boolean) {
  if (current.id !== incoming.id || base.id !== incoming.id) return "ignore";
  if (inFlight || pending) return "wait";
  if (base.revisionId === incoming.revisionId && base.layoutVersion === incoming.layoutVersion) return "unchanged";
  if (stableJSON(projectContent(current)) !== stableJSON(projectContent(base)) ||
      stableJSON(current.positions) !== stableJSON(base.positions)) return "conflict";
  return "adopt";
}
