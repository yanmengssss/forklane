import { request } from "../../../utils/request";
import type { CreativeDeliverable, ProjectEventPage, ProjectRevision } from "../types/creative";
import type { ProjectResponse } from "../types/api";

// ListDeliverables loads saved creative documents independently of internal chat jobs.
export async function listDeliverables(projectId: string) {
  return (await request.get<{ items: CreativeDeliverable[] }>(`/projects/${encodeURIComponent(projectId)}/deliverables`)).items;
}

// ListProjectEvents reads the next ordered page of durable project changes.
export function listProjectEvents(projectId: string, after = 0) {
  return request.get<ProjectEventPage>(`/projects/${encodeURIComponent(projectId)}/events`, { params: { after, limit: 100 } });
}

// ListRevisions retrieves recoverable story versions for the owned project.
export async function listRevisions(projectId: string) {
  return (await request.get<{ items: ProjectRevision[] }>(`/projects/${encodeURIComponent(projectId)}/revisions`)).items;
}

// RestoreRevision restores story content while preserving current canvas positions.
export async function restoreRevision(projectId: string, baseRevisionId: string, revisionId: string, key: string) {
  return (await request.post<ProjectResponse>(`/projects/${encodeURIComponent(projectId)}/restorations`,
    { baseRevisionId, revisionId }, { headers: { "Idempotency-Key": key } })).project;
}

// ExportBundle retrieves a portable editable project with its media resources.
export async function exportBundle(projectId: string) {
  return (await request.get<{ bundle: Record<string, unknown> }>(`/projects/${encodeURIComponent(projectId)}/bundle`, { timeout: 120000 })).bundle;
}

// ImportBundle creates a separate project from an editable Forklane bundle.
export async function importBundle(bundle: unknown, key: string) {
  return (await request.post<ProjectResponse>("/projects/import", { bundle },
    { headers: { "Idempotency-Key": key }, timeout: 120000 })).project;
}
