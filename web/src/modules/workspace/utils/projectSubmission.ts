import { stableJSON } from "./projectData";
import type { Project } from "../types/project";

type OperationKind = "create" | "content" | "layout";
type SubmissionPayload = Record<string, unknown>;
interface PendingOperation {
  kind: OperationKind;
  sourceId: string;
  projectId: string;
  payload: SubmissionPayload;
  base: Project;
  signature: string;
  key: string;
}
interface SubmissionJournal {
  read(): PendingOperation | null;
  write(value: PendingOperation | null): void;
}
type SubmissionApi = Record<
  OperationKind,
  (id: string, payload: SubmissionPayload, key: string) => Promise<Project>
>;

// ProjectContent selects the fields governed by story revisions.
export function projectContent(project: Project) {
  const { title, theme, style, mode, story } = project;
  return { title, theme, style, mode, story };
}

// CreateSubmissionJournal retains unresolved writes in memory for safe retries.
export function createSubmissionJournal(): SubmissionJournal {
  let pending: PendingOperation | null = null;
  return {
    // Read returns the unresolved request without replacing its payload or key.
    read() {
      return pending;
    },
    // Write tracks a request before allowing it to reach the server.
    write(value: PendingOperation | null) {
      pending = value;
    },
  };
}

// ApplyAcknowledgement advances only the version axis belonging to the confirmed write.
function applyAcknowledgement(
  base: Project,
  result: Project,
  kind: OperationKind,
): Project {
  if (kind === "create") return result;
  if (kind === "content")
    return {
      ...result,
      positions: base.positions,
      layoutVersion: base.layoutVersion,
    };
  return {
    ...base,
    positions: result.positions,
    layoutVersion: result.layoutVersion,
    eventCursor: result.eventCursor,
  };
}

// PersistSnapshot resolves unknown writes before submitting newer content with new request keys.
export async function persistSnapshot(
  snapshot: Project,
  acknowledged: Project | null,
  journal: SubmissionJournal,
  api: SubmissionApi,
  publish: (confirmed: Project) => void,
): Promise<Project> {
  let server = acknowledged || snapshot;
  const firstSave = !acknowledged;

  // Submit records an operation and preserves its original request after uncertain failures.
  async function submit(operation: PendingOperation) {
    journal.write(operation);
    let result;
    try {
      result = await api[operation.kind](
        operation.projectId,
        operation.payload,
        operation.key,
      );
    } catch (error) {
      if (
        error &&
        typeof error === "object" &&
        "status" in error &&
        typeof error.status === "number" &&
        error.status >= 400 &&
        error.status < 500
      )
        journal.write(null);
      throw error;
    }
    server = applyAcknowledgement(
      operation.base || server,
      result,
      operation.kind,
    );
    publish(server);
    journal.write(null);
  }

  // Write creates a fresh key only for a new logical submission.
  async function write(kind: OperationKind, payload: SubmissionPayload) {
    await submit({
      kind,
      sourceId: snapshot.id,
      projectId: server.id,
      payload,
      base: server,
      signature: stableJSON(payload),
      key: crypto.randomUUID(),
    });
  }

  const unresolved = journal.read();
  if (unresolved) {
    if (
      unresolved.sourceId !== snapshot.id &&
      unresolved.projectId !== snapshot.id
    )
      throw new Error("另一个作品仍有待确认的保存，请先恢复其草稿并重试");
    await submit(unresolved);
  }
  if (!server.revisionId) {
    await write("create", {
      ...projectContent(snapshot),
      positions: snapshot.positions,
    });
    return server;
  }
  if (
    (firstSave && !unresolved) ||
    stableJSON(projectContent(snapshot)) !== stableJSON(projectContent(server))
  ) {
    await write("content", {
      ...projectContent(snapshot),
      baseRevisionId: server.revisionId,
    });
  }
  if (
    (firstSave && !unresolved) ||
    stableJSON(snapshot.positions) !== stableJSON(server.positions)
  ) {
    await write("layout", {
      positions: snapshot.positions,
      baseLayoutVersion: server.layoutVersion,
    });
  }
  return server;
}
