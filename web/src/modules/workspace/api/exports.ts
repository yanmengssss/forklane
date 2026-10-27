import { request } from "../../../utils/request";

export interface ProjectExport {
  id: string;
  revisionId: string;
  size: number;
}

// CreateExport freezes the saved project revision as one self-contained HTML file.
export async function createExport(projectId: string, revisionId: string) {
  return (await request.post<{ export: ProjectExport }>(
    `/projects/${encodeURIComponent(projectId)}/exports`,
    { revisionId },
  )).export;
}

// ExportFileUrl points to the authorized HTML preview or download.
export function exportFileUrl(projectId: string, exportId: string, download = false) {
  const path = `/api/v1/projects/${encodeURIComponent(projectId)}/exports/${encodeURIComponent(exportId)}/file`;
  return download ? `${path}?download=1` : path;
}
