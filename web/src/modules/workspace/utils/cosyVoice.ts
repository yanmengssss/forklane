import { COSY_MODELS } from "../enum/cosyVoice";
import type { Option, TimelineState } from "../types/timeline";

// CosyModel checks the exact model prefix embedded in a Bailian Voice ID.
export function cosyModel(id = "") {
  return COSY_MODELS.find((m) => id.startsWith(m.value + "-") && /^[A-Za-z0-9_-]{1,160}$/.test(id.slice(m.value.length + 1)));
}

// DirectionLength counts each Han character twice in a performance direction.
export function directionLength(value = "") {
  return Array.from(value).reduce((n, ch) => n + (/\p{Script=Han}/u.test(ch) ? 2 : 1), 0);
}

// LibraryKey scopes local voice aliases to the active project.
function libraryKey(pid: string) {
  return "forklane:cosyvoice:v1:" + pid;
}

// ReadVoiceLibrary reads only valid custom IDs and display labels, without any provider credentials.
export function readVoiceLibrary(pid: string): Option[] {
  try {
    const options = JSON.parse(localStorage.getItem(libraryKey(pid)) || "[]");
    return options.filter((o: Option) => typeof o?.value === "string" && cosyModel(o.value) && typeof o.label === "string");
  } catch {
    return [];
  }
}

// RememberVoice stores the alias for reuse in other nodes in this browser.
export function rememberVoice(pid: string, voice: Option) {
  localStorage.setItem(
    libraryKey(pid),
    JSON.stringify([voice, ...readVoiceLibrary(pid).filter((v) => v.value !== voice.value)]),
  );
}

// MergeVoices keeps local aliases first and removes duplicate IDs from other sources.
export function mergeVoices(...groups: (readonly Option[])[]) {
  const unique = new Map<string, Option>();
  for (const group of groups) for (const v of group) if (!unique.has(v.value)) unique.set(v.value, v);
  return Array.from(unique.values());
}

// PreferredVoice selects Plus for new work when a configured Plus voice exists.
export function preferredVoice(voices: Option[]) {
  for (const m of COSY_MODELS) {
    const v = voices.find((item) => cosyModel(item.value)?.value === m.value);
    if (v) return v.value;
  }
  return "yunxi";
}

// WithSavedVoices restores bound server IDs even in another browser with no local aliases.
export function withSavedVoices(current: Option[], audio: TimelineState["audio"]) {
  const result = current.slice();
  for (const id of [audio.narratorVoice, ...Object.values(audio.characterVoices), ...audio.edit.tracks.map((t) => t.voice)]) {
    const m = cosyModel(id);
    if (id && m && !result.some((v) => v.value === id))
      result.push({ value: id, label: m.short + " · " + id.slice(m.value.length + 1) });
  }
  return result;
}
