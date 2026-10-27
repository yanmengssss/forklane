import type { Project } from "../types/project";

// StableJSON compares persisted JSON independently of object key order.
export function stableJSON(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(stableJSON).join(",")}]`;
  if (value && typeof value === "object")
    return `{${Object.keys(value)
      .sort()
      .map(
        (key) =>
          `${JSON.stringify(key)}:${stableJSON((value as Record<string, unknown>)[key])}`,
      )
      .join(",")}}`;
  return JSON.stringify(value);
}

// WithChoiceIds assigns stable choice identifiers before any server request.
export function withChoiceIds(project: Project): Project {
  return {
    ...project,
    story: Object.fromEntries(
      Object.entries(project.story).map(([id, scene]) => [
        id,
        {
          ...scene,
          lines: scene.lines || [],
          ...(scene.choices
            ? {
                choices: scene.choices.map((choice) => ({
                  ...choice,
                  id: choice.id || crypto.randomUUID(),
                })),
              }
            : {}),
        },
      ]),
    ),
  };
}
