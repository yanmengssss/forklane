import { request } from "../../../utils/request";
import type { Project } from "../types/project";
import type { ProjectResponse, ProjectSummary } from "../types/api";

// ListProjects returns persisted projects for the workspace selector.
export async function listProjects() {
  return (await request.get<{ items: ProjectSummary[] }>("/projects")).items;
}
// GetProject retrieves the latest content and layout version.
export async function getProject(id: string) {
  return (
    await request.get<ProjectResponse>(`/projects/${encodeURIComponent(id)}`)
  ).project;
}
// CreateProject imports the current local draft as a server project.
export async function createProject(project: Partial<Project>, key: string) {
  return (
    await request.post<ProjectResponse>("/projects", project, {
      headers: { "Idempotency-Key": key },
    })
  ).project;
}
// ChangeProject saves content against its acknowledged base revision.
export async function changeProject(id: string, content: object, key: string) {
  return (
    await request.post<ProjectResponse>(
      `/projects/${encodeURIComponent(id)}/changes`,
      content,
      {
        headers: { "Idempotency-Key": key },
      },
    )
  ).project;
}
// ChangeLayout saves positions independently of story revisions.
export async function changeLayout(id: string, layout: object, key: string) {
  return (
    await request.put<ProjectResponse>(
      `/projects/${encodeURIComponent(id)}/layout`,
      layout,
      {
        headers: { "Idempotency-Key": key },
      },
    )
  ).project;
}
