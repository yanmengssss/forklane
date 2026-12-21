export const BGM_MOOD_OPTIONS = [
  { value: "calm", label: "温情日常" },
  { value: "tense", label: "悬疑紧张" },
  { value: "sad", label: "感伤克制" },
  { value: "mystery", label: "神秘压抑" },
  { value: "none", label: "无配乐" },
] as const;

export const AMBIENCE_OPTIONS = [
  { value: "none", label: "无环境音" },
  { value: "rain", label: "雨夜" },
  { value: "wind", label: "风声海风" },
  { value: "city", label: "城市车流" },
  { value: "night", label: "深夜虫鸣" },
  { value: "cafe", label: "室内低噪" },
] as const;

export const VOICE_OPTIONS = [
  { value: "yunxi", label: "云希 · 沉稳男声" },
  { value: "xiaoxiao", label: "晓晓 · 自然女声" },
  { value: "xiaoyi", label: "晓伊 · 清冷女声" },
  { value: "yunjian", label: "云健 · 磁性男声" },
  { value: "yunyang", label: "云扬 · 播音男声" },
] as const;

export const VOICE_RATE_OPTIONS = [
  { value: "-30%", label: "0.7x 舒缓低沉" },
  { value: "-15%", label: "0.85x 偏慢克制" },
  { value: "+0%", label: "1.0x 正常语速" },
  { value: "+15%", label: "1.15x 偏快紧迫" },
  { value: "+30%", label: "1.3x 急促紧张" },
] as const;

export const VOICE_PITCH_OPTIONS = [
  { value: "-10Hz", label: "低沉 (-10Hz)" },
  { value: "-5Hz", label: "稍低 (-5Hz)" },
  { value: "+0Hz", label: "自然 (0Hz)" },
  { value: "+5Hz", label: "稍高 (+5Hz)" },
  { value: "+10Hz", label: "清亮 (+10Hz)" },
] as const;

export const PAUSE_AFTER_OPTIONS = [
  { value: "0", label: "无额外停顿" },
  { value: "300", label: "0.3 秒气口" },
  { value: "600", label: "0.6 秒停顿" },
  { value: "1000", label: "1.0 秒留白" },
  { value: "1500", label: "1.5 秒长停顿" },
] as const;

export const SPEAKER_COLORS = [
  "#FFE082",
  "#80DEEA",
  "#FFAB91",
  "#A5D6A7",
  "#CE93D8",
] as const;

// SpeakerColor returns a deterministic readable subtitle color matching the server ASS palette.
export function speakerColor(speaker?: string): string {
  const trimmed = (speaker || "").trim();
  if (!trimmed || trimmed === "旁白") return "#FFFFFF";
  let hash = 2166136261;
  for (let i = 0; i < trimmed.length; i++) {
    hash ^= trimmed.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  return SPEAKER_COLORS[(hash >>> 0) % SPEAKER_COLORS.length];
}

// StorageKey isolates cast choices by project.
function storageKey(projectId: string) {
  return `forklane:voice-cast:${projectId}`;
}

// LoadCharacterVoices returns the saved speaker-to-voice map for one project.
export function loadCharacterVoices(projectId: string): Record<string, string> {
  if (!projectId || typeof localStorage === "undefined") return {};
  try {
    const raw = localStorage.getItem(storageKey(projectId));
    if (!raw) return {};
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === "object" ? (parsed as Record<string, string>) : {};
  } catch {
    return {};
  }
}

// SaveCharacterVoice binds or clears a character's default TTS voice across the whole project.
export function saveCharacterVoice(projectId: string, characterName: string, voice: string) {
  if (!projectId || !characterName.trim() || typeof localStorage === "undefined") return;
  const current = loadCharacterVoices(projectId);
  const name = characterName.trim();
  if (!voice || voice === "default") {
    delete current[name];
  } else {
    current[name] = voice;
  }
  try {
    localStorage.setItem(storageKey(projectId), JSON.stringify(current));
  } catch {
    // Ignore storage quota errors in private browsing.
  }
}
