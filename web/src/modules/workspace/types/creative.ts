export interface CreativeDeliverable {
  id: string;
  projectId: string;
  revisionId: string;
  kind: string;
  content: Record<string, unknown>;
  source: string;
  createdAt: string;
  outdated: boolean;
}

export interface ProjectEvent {
  sequence: number;
  type: string;
  revisionId: string;
  createdAt: string;
}

export interface ProjectEventPage {
  items: ProjectEvent[];
  nextCursor: number;
  hasMore: boolean;
}

export interface ProjectRevision {
  id: string;
  title: string;
  createdAt: string;
}

export interface McpCredential {
  id: string;
  name: string;
  createdAt: string;
  expiresAt: string;
}
