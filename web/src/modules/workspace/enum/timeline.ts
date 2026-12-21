export const TRACKS = {
  video: { label: "画面", color: "#a69aff" },
  voice: { label: "人声", color: "#60dfbd" },
  subtitle: { label: "字幕", color: "#f4c66b" },
  bgm: { label: "配乐", color: "#d29df9" },
  ambience: { label: "环境", color: "#7ab8fc" },
  effect: { label: "音效", color: "#fa9680" },
} as const;
export type TrackKind = keyof typeof TRACKS;
export const TRACK_KINDS = Object.keys(TRACKS) as TrackKind[];
export const MOTIONS = [
  { value: "off", label: "固定画面" },
  { value: "in", label: "缓慢推近" },
  { value: "out", label: "缓慢拉远" },
];
export const POSITIONS = [
  { value: "bottom", label: "底部" },
  { value: "middle", label: "居中" },
  { value: "top", label: "顶部" },
];
export const EMOTIONS = [
  { value: "auto", label: "自动表演" },
  { value: "neutral", label: "平静" },
  { value: "happy", label: "开心" },
  { value: "sad", label: "悲伤" },
  { value: "angry", label: "愤怒" },
  { value: "surprised", label: "惊讶" },
  { value: "fearful", label: "恐惧" },
  { value: "disgusted", label: "厌恶" },
];
export const TEXT_COLORS = [
  { value: "#FFFFFF", label: "纯白" },
  { value: "#FFE082", label: "暖黄" },
  { value: "#80DEEA", label: "浅蓝" },
  { value: "#FFAB91", label: "橙红" },
  { value: "#A5D6A7", label: "薄荷绿" },
  { value: "#CE93D8", label: "淡紫" },
];
export const MAX_SHOTS = 64;
export const MAX_TIMELINE_MS = 600000;
