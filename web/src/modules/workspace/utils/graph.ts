import type { Story, Positions } from "../types/project";

// ComputePositions places story nodes in columns according to their reachable depth.
export function computePositions(story: Story): Positions {
  const ids = Object.keys(story);
  const depths = Object.fromEntries(ids.map((id) => [id, 0]));
  const incoming = Object.fromEntries(ids.map((id) => [id, 0]));
  Object.values(story).forEach((scene) => {
    (scene.choices || []).forEach((choice) => {
      if (story[choice.next]) incoming[choice.next] += 1;
    });
  });
  const queue = ids.filter((id) => incoming[id] === 0);
  while (queue.length) {
    const id = queue.shift()!;
    for (const choice of story[id].choices || []) {
      if (!story[choice.next]) continue;
      depths[choice.next] = Math.max(depths[choice.next], depths[id] + 1);
      incoming[choice.next] -= 1;
      if (incoming[choice.next] === 0) queue.push(choice.next);
    }
  }
  const columns: Record<number, string[]> = {};
  ids.forEach((id) => {
    const depth = depths[id];
    (columns[depth] ||= []).push(id);
  });
  return Object.fromEntries(
    Object.entries(columns).flatMap(([depth, column]) =>
      column.map((id, index) => [
        id,
        { x: Number(depth) * 370 + 90, y: index * 420 + 80 },
      ]),
    ),
  );
}

// AnalyzeStory distinguishes genuine branching nodes from linear story segments and endings.
export function analyzeStory(story: Story) {
  const values = Object.values(story);
  return {
    nodes: values.length,
    decisionNodes: values.filter(
      (node) =>
        !node.ending &&
        (node.choices?.length || 0) >= 2 &&
        new Set(node.choices?.map((choice) => choice.next)).size >= 2,
    ).length,
    choices: values.reduce(
      (count, node) => count + (node.choices?.length || 0),
      0,
    ),
    endings: values.filter((node) => node.ending).length,
  };
}

// CreatesCycle detects whether a candidate connection returns to its source.
export function createsCycle(story: Story, source: string, target: string) {
  const visited = new Set();
  const queue = [target];
  while (queue.length) {
    const id = queue.pop()!;
    if (id === source) return true;
    if (visited.has(id)) continue;
    visited.add(id);
    queue.push(...(story[id]?.choices || []).map((choice) => choice.next));
  }
  return false;
}

// SceneOrder lists each scene once, following the opening choices by depth before disconnected scenes.
export function sceneOrder(story: Story) {
  const ids = Object.keys(story);
  const pending = new Set(ids);
  const ordered: string[] = [];
  for (const root of ["start", ...ids]) {
    if (!pending.delete(root)) continue;
    let cursor = ordered.length;
    ordered.push(root);
    while (cursor < ordered.length) {
      for (const choice of story[ordered[cursor++]].choices || []) {
        if (pending.delete(choice.next)) ordered.push(choice.next);
      }
    }
  }
  return ordered;
}
