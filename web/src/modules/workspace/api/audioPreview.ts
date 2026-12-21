import { request } from "../../../utils/request";
import type { Scope, Span, TimelineState } from "../types/timeline";
const baseURL = import.meta.env?.VITE_API_BASE_URL || "/api/v1";

// FetchTtsPreview gets one complete utterance and the asset ID used by the final mix.
export async function fetchTtsPreview({ text, voice, rate, pitch, emotion, instruction }: Partial<Span>, signal?: AbortSignal) {
  const result = await request.postAudio("/audio/tts-preview", { text, voice, rate, pitch, emotion, instruction }, signal);
  const asset = String(result.headers["x-audio-asset"] || "");
  if (!asset) throw new Error("请更新配音服务后再合成");
  return { asset, blob: result.data };
}

// AudioUrl resolves user-owned recordings or the same loop used during rendering.
export function audioUrl(clip: Span) {
  if (clip.asset) return baseURL + "/audio/clips/" + encodeURIComponent(clip.asset);
  if (!clip.preset || clip.kind === "voice" || clip.kind === "subtitle") return "";
  return (
    baseURL +
    "/audio/track-preview?" +
    new URLSearchParams({ category: clip.kind === "bgm" ? "bgm" : "ambience", preset: clip.preset, seconds: "16" })
  );
}

// AudioBytes resolves a single verified recording or preset for Web Audio.
export function audioBytes(clip: Span) {
  return request.audioBytes(audioUrl(clip));
}

// UploadAudio stores the original audio in the current user's media namespace.
export function uploadAudio(file: File) {
  return request.post<{ asset: string }>("/audio/clips", file, {
    headers: { "Content-Type": "application/octet-stream" },
    timeout: 90000,
  });
}

// ListVoices gets the public voice catalogue without passing credentials to the browser.
export async function listVoices() {
  const { items, cosyVoiceConfigured } = await request.get<{
    cosyVoiceConfigured: boolean;
    items: { id: string; label: string }[];
  }>("/audio/voices");
  return { configured: cosyVoiceConfigured, items: items.map(({ id, label }) => ({ value: id, label })) };
}

// DesignVoice sends a user-requested description and preview sentence to the project's speech service.
export function designVoice(model: string, prompt: string, text: string) {
  return request.post<{ id: string; preview: string }>("/audio/voices", { model, prompt, text }, { timeout: 90000 });
}

// TimelinePath scopes the draft to a single immutable story revision.
function timelinePath(scope: Scope) {
  return (
    "/projects/" +
    encodeURIComponent(scope.projectId) +
    "/revisions/" +
    encodeURIComponent(scope.revisionId) +
    "/nodes/" +
    encodeURIComponent(scope.nodeId) +
    "/timeline"
  );
}

// ReadTimeline retrieves the server version before enabling edits.
export function readTimeline(scope: Scope) {
  return request.get<TimelineState & { version: number }>(timelinePath(scope));
}

// WriteTimeline saves a snapshot conditionally against its known version.
export function writeTimeline(scope: Scope, state: TimelineState, version: number) {
  return request.put<{ version: number }>(timelinePath(scope), { ...state, version });
}
