import { useEffect, useRef, useState } from "react";
import { message } from "../../../components/message";
import { stableJSON } from "./projectData";
import { createEmptyProject } from "./story";
import { createAiChanges } from "./aiChanges";
import {
  listProjects,
  getProject,
  createProject,
  changeProject,
  changeLayout,
} from "../api/projects";
import { restoreServerProject } from "./restoreCheckpoint";
import {
  projectContent,
  createSubmissionJournal,
  persistSnapshot,
} from "./projectSubmission";
import type { Dispatch, SetStateAction } from "react";
import type { Project } from "../types/project";
import type { ProjectSummary } from "../types/api";
import { ApiError, errorMessage } from "../../../utils/request";
import { useProjectStartup } from "./useProjectStartup";
import { useExternalProject } from "./useExternalProject";

// UseServerProjects loads and automatically persists the authenticated user's projects.
export function useServerProjects(
  project: Project,
  setProject: Dispatch<SetStateAction<Project>>,
  onOpen: (project: Project) => void,
  onProposalApplied: (project: Project) => void,
) {
  const [items, setItems] = useState<ProjectSummary[]>([]);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [loading, setLoading] = useState(true);
  const latest = useRef(project);
  const acknowledged = useRef<Project | null>(null);
  const running = useRef(false);
  const journal = useRef(createSubmissionJournal());
  latest.current = project;
  const dirty =
    project.id !== "local" &&
    acknowledged.current?.id === project.id &&
    (stableJSON(projectContent(project)) !==
      stableJSON(projectContent(acknowledged.current)) ||
      stableJSON(project.positions) !==
        stableJSON(acknowledged.current.positions));
  // Publish acknowledges a server version without overwriting newer editor content.
  function publish(snapshot: Project, confirmed: Project) {
    acknowledged.current = confirmed;
    setProject((current) =>
      current.id !== snapshot.id && current.id !== confirmed.id
        ? current
        : {
            ...current,
            id: confirmed.id,
            revisionId: confirmed.revisionId,
            layoutVersion: confirmed.layoutVersion,
            eventCursor: confirmed.eventCursor,
          },
    );
  }

  // Persist submits content and layout changes with their independent versions.
  async function persist(snapshot: Project, base = acknowledged.current) {
    const result = await persistSnapshot(
      snapshot,
      base,
      journal.current,
      {
        create: (_, payload, key) => createProject(payload, key),
        content: changeProject,
        layout: changeLayout,
      },
      (confirmed) => publish(snapshot, confirmed),
    );
    setItems((current) => [
      result,
      ...current.filter((item) => item.id !== result.id),
    ]);
    setFailed(false);
    return result;
  }

  // ReportSaveError keeps the current editor visible and offers a retry.
  function reportSaveError(error: unknown) {
    setFailed(true);
    if (
      error instanceof ApiError &&
      (error.data?.currentRevisionId ||
        error.data?.currentLayoutVersion !== undefined)
    ) {
      setBlocked(true);
      message.warning("服务端版本已变化，请刷新作品后重试。");
    } else message.error(`${errorMessage(error)}；请重试保存。`);
  }

  // Save sends the latest changed snapshot to the server.
  async function save() {
    if (running.current || blocked) return false;
    const snapshot = latest.current;
    if (snapshot.id === "local" && !Object.keys(snapshot.story).length)
      return true;
    if (snapshot.id !== "local" && !dirty && !journal.current.read())
      return true;
    running.current = true;
    setBusy(true);
    try {
      await persist(snapshot);
      return true;
    } catch (error) {
      reportSaveError(error);
      return false;
    } finally {
      running.current = false;
      setBusy(false);
    }
  }

  const { applyProposal, refreshFromGeneration } = createAiChanges({
    latest: () => latest.current,
    acknowledged: () => acknowledged.current,
    acknowledge: (next) => {
      acknowledged.current = next;
    },
    pending: () => !!journal.current.read(),
    save,
    persist,
    applied: onProposalApplied,
    setBusy,
    setRunning: (value) => {
      running.current = value;
    },
    setBlocked,
    reportSaveError,
  });

  // Refresh loads the account's current server project menu.
  async function refresh() {
    try {
      setItems(await listProjects());
    } catch (error) {
      message.error(errorMessage(error));
    }
  }

  // Open saves current edits before loading another owned project.
  async function open(id: string) {
    if (!id || running.current || id === latest.current.id) return;
    if (!(await save())) return;
    running.current = true;
    setBusy(true);
    try {
      const next = await getProject(id);
      acknowledged.current = next;
      onOpen(next);
      setFailed(false);
      setBlocked(false);
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      running.current = false;
      setBusy(false);
    }
  }

  // StartNew opens the starter after saving the current work.
  async function startNew() {
    if (running.current || !(await save())) return;
    acknowledged.current = null;
    onOpen(createEmptyProject());
    setFailed(false);
    setBlocked(false);
  }

  // Create writes a new project before opening its editor.
  async function create(next: Project) {
    if (running.current || !(await save())) return;
    running.current = true;
    setBusy(true);
    try {
      const result = await persist(next, null);
      acknowledged.current = result;
      onOpen(result);
    } catch (error) {
      reportSaveError(error);
    } finally {
      running.current = false;
      setBusy(false);
    }
  }

  // RecoverConflict saves unsynced edits as another owned server project.
  async function recoverConflict() {
    if (!blocked || running.current) return;
    running.current = true;
    setBusy(true);
    const snapshot = latest.current;
    try {
      const result = await createProject(
        {
          ...projectContent(snapshot),
          title: `${snapshot.title} 副本`,
          positions: snapshot.positions,
        },
        crypto.randomUUID(),
      );
      acknowledged.current = result;
      setItems((current) => [result, ...current]);
      onOpen(result);
      setBlocked(false);
      setFailed(false);
      message.success("已保存为新作品");
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      running.current = false;
      setBusy(false);
    }
  }
  // RestoreToMessage flushes local edits, restores the server checkpoint, and resets the editor baseline.
  async function restoreToMessage(conversationId: string, messageId: string) {
    if (running.current || blocked || !(await save())) return false;
    running.current = true;
    setBusy(true);
    try {
      return await restoreServerProject(latest.current.id, conversationId, messageId, (restored) => {
        acknowledged.current = restored;
        journal.current.write(null);
        onOpen(restored);
      });
    } finally {
      running.current = false;
      setBusy(false);
    }
  }
  // AdoptProject opens a confirmed import, restoration or external update as the editor baseline.
  function adoptProject(next: Project) {
    acknowledged.current = next;
    journal.current.write(null);
    setItems((current) => [next, ...current.filter((item) => item.id !== next.id)]);
    setFailed(false);
    setBlocked(false);
    onOpen(next);
  }
  useProjectStartup({ latest: () => latest.current, list: setItems, adopt: adoptProject, finish: () => setLoading(false) });
  useExternalProject(project.id, {
    latest: () => latest.current,
    acknowledged: () => acknowledged.current,
    inFlight: () => running.current || loading,
    pending: () => !!journal.current.read(),
    adopt: adoptProject,
    block: () => setBlocked(true),
  });

  useEffect(() => {
    if (!dirty || busy || failed || blocked || loading) return;
    const timer = setTimeout(save, 500);
    return () => clearTimeout(timer);
  }, [project, busy, failed, blocked, loading]);

  useEffect(() => {
    // WarnBeforeUnload protects edits while a server write is still pending.
    function warnBeforeUnload(event: BeforeUnloadEvent) {
      if (!dirty && !busy) return;
      event.preventDefault();
      event.returnValue = "";
    }
    window.addEventListener("beforeunload", warnBeforeUnload);
    return () => window.removeEventListener("beforeunload", warnBeforeUnload);
  }, [dirty, busy]);

  return {
    items,
    busy,
    failed,
    blocked,
    loading,
    dirty,
    save,
    // SavedSnapshot returns the acknowledged version after an explicit save.
    savedSnapshot: () => acknowledged.current,
    applyProposal,
    refreshFromGeneration,
    open,
    refresh,
    startNew,
    create,
    recoverConflict,
    restoreToMessage,
    adoptProject,
  };
}
