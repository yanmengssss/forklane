import { useEffect, useMemo, useRef, useState } from "react";
import type { Project, Story } from "../types/project";
import type { Connection, Edge, ReactFlowInstance } from "@xyflow/react";
import type { StoryFlowNode } from "../components/StoryNode";
import { sceneOrder } from "./graph";
import { message } from "../../../components/message";
import { withChoiceIds } from "./projectData";
import {
  createEmptyProject,
  computePositions,
  analyzeStory,
  createsCycle,
} from "./story";

// UseWorkspace manages the in-memory canvas, reversible edits and canvas actions.
export function useWorkspace() {
  const [project, setProject] = useState<Project>(() =>
    withChoiceIds(createEmptyProject()),
  );
  const [selected, setSelected] = useState<string | null>(null);
  const [nodes, setNodes] = useState<StoryFlowNode[]>([]);
  const [playId, setPlayId] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [history, setHistory] = useState<Project[]>([]);
  const [future, setFuture] = useState<Project[]>([]);
  const flow = useRef<ReactFlowInstance<StoryFlowNode, Edge> | null>(null);
  const stats = analyzeStory(project.story);
  const isEmpty = !stats.nodes;
  const scene = selected ? project.story[selected] : undefined;
  const edges = useMemo<Edge[]>(
    () =>
      Object.entries(project.story).flatMap(([id, node]) =>
        (node.choices || [])
          .map((choice, index) => ({
            id: `${id}-${index}`,
            source: id,
            target: choice.next,
            sourceHandle: `choice-${index}`,
            type: "smoothstep",
            style: {
              stroke: id === selected ? "var(--brand)" : "var(--connection)",
              strokeWidth: id === selected ? 2 : 1.4,
            },
          }))
          .filter((edge) => project.story[edge.target]),
      ),
    [project.story, selected],
  );

  useEffect(() => {
    const positions = computePositions(project.story);
    setNodes(
      sceneOrder(project.story).map((id, index) => ({
        id,
        type: "story" as const,
        position: project.positions[id] || positions[id],
        selected: id === selected,
        data: { scene: project.story[id], number: index + 1, onEdit: setSelected },
      })),
    );
  }, [project, selected]);

  // Commit records a reversible content or layout change.
  function commit(next: Project) {
    if (JSON.stringify(next) === JSON.stringify(project)) return;
    setHistory((items) => [...items.slice(-29), project]);
    setFuture([]);
    setProject(withChoiceIds(next));
  }
  // Fit frames all nodes after the graph finishes updating.
  function fit() {
    setTimeout(
      () =>
        flow.current?.fitView({ padding: 0.18, duration: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 300, maxZoom: 0.85 }),
      100,
    );
  }
  // OpenProject replaces the active in-memory project and frames its contents.
  function openProject(next: Project) {
    setProject(withChoiceIds(next));
    setHistory([]);
    setFuture([]);
    setSelected(null);
    setSearch("");
    fit();
  }
  // UpdateScene applies an edit and rejects cyclic choice connections.
  function updateScene(patch: Partial<Story[string]>) {
    if (!selected || !scene) return;
    if (
      patch.choices?.some(
        (choice) =>
          choice.next && createsCycle(project.story, selected, choice.next),
      )
    )
      return message.warning("这条连接会形成循环，请选择后续节点");
    commit({
      ...project,
      story: { ...project.story, [selected]: { ...scene, ...patch } },
    });
  }
  // Connect binds a dragged choice handle to a valid target scene.
  function connect(connection: Connection) {
    if (!connection.source || !connection.target) return;
    if (createsCycle(project.story, connection.source, connection.target))
      return message.warning("这条连接会形成循环");
    const index = Number(connection.sourceHandle?.replace("choice-", ""));
    const source = project.story[connection.source];
    if (!source?.choices?.[index]) return;
    const choices = source.choices.map((choice, item) =>
      item === index ? { ...choice, next: connection.target } : choice,
    );
    commit({
      ...project,
      story: { ...project.story, [connection.source]: { ...source, choices } },
    });
    message.success("分支已连接");
  }
  // AddScene appends a blank scene and optionally connects it to the selected node.
  function addScene(withBranch = false) {
    const id = `scene-${Date.now()}`;
    const story: Story = {
      ...project.story,
      [id]: {
        title: "新的剧情片段",
        chapter: "待完善",
        lines: ["在这里写下这一段故事。"],
        shots: [],
        choices: [],
      },
    };
    if (withBranch && scene && selected)
      story[selected] = {
        ...scene,
        choices: [
          ...(scene.choices || []),
          { text: "新的选择", next: id, detail: "" },
        ],
      };
    const base = nodes.find((node) => node.id === selected)?.position || {
      x: 0,
      y: 0,
    };
    commit({
      ...project,
      story,
      positions: {
        ...project.positions,
        [id]: { x: base.x + 350, y: base.y + 310 },
      },
    });
    setSelected(id);
    message.success(withBranch ? "已添加后续分支" : "已添加剧情片段");
  }
  // DeleteScene removes a scene and clears incoming option targets while preserving their text.
  function deleteScene() {
    if (!selected) return;
    const story = structuredClone(project.story);
    delete story[selected];
    Object.values(story).forEach((node) => {
      node.choices = node.choices?.map((choice) =>
        choice.next === selected ? { ...choice, next: "" } : choice,
      );
    });
    commit({ ...project, story });
    setSelected(null);
    message.info("片段已删除，相关选项等待重新连接；可撤销");
  }
  // Undo restores the previous canvas snapshot.
  function undo() {
    if (!history.length) return;
    setFuture((items) => [project, ...items]);
    setProject({
      ...history.at(-1)!,
      id: project.id,
      revisionId: project.revisionId,
      layoutVersion: project.layoutVersion,
    });
    setHistory((items) => items.slice(0, -1));
  }
  // Redo reapplies the next canvas snapshot.
  function redo() {
    if (!future.length) return;
    setHistory((items) => [...items, project]);
    setProject({
      ...future[0],
      id: project.id,
      revisionId: project.revisionId,
      layoutVersion: project.layoutVersion,
    });
    setFuture((items) => items.slice(1));
  }
  // FocusScene selects a search result and centers the viewport on it.
  function focusScene(id: string) {
    setSelected(id);
    const node = nodes.find((item) => item.id === id);
    if (node)
      flow.current?.setCenter(node.position.x + 130, node.position.y + 170, {
        zoom: 0.9,
        duration: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 300,
      });
    setSearch("");
  }
  return {
    project,
    setProject,
    selected,
    setSelected,
    nodes,
    setNodes,
    playId,
    setPlayId,
    search,
    setSearch,
    history,
    future,
    flow,
    stats,
    isEmpty,
    scene,
    edges,
    commit,
    fit,
    openProject,
    updateScene,
    connect,
    addScene,
    deleteScene,
    undo,
    redo,
    focusScene,
  };
}
