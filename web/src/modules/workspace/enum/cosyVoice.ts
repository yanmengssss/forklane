export const COSY_MODELS = [
  { value: "cosyvoice-v3.5-plus", label: "CosyVoice 3.5 Plus", short: "Plus" },
  { value: "cosyvoice-v3.5-flash", label: "CosyVoice 3.5 Flash", short: "Flash" },
] as const;
export const COSY_MODES = [
  { value: "design", label: "文字设计音色" },
  { value: "existing", label: "使用已有 Voice ID" },
] as const;
export const COSY_PITCH = [-10, -5, 0, 5, 10].map((n) => ({
  value: (n >= 0 ? "+" : "") + n + "Hz",
  label: (1 + n / 100).toFixed(2) + "×",
}));
