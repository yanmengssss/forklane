import type { TrackKind } from "../enum/timeline";
import type { VideoFrameInput } from "./api";

export type Picture = VideoFrameInput & { clipId: string; durationMs: number; shotId: string };
export type SoundKind = Exclude<TrackKind, "video">;
export type Span = {
  id: string;
  kind: SoundKind;
  startMs: number;
  durationMs: number;
  text?: string;
  speaker?: string;
  voice?: string;
  rate?: string;
  pitch?: string;
  emotion?: string;
  instruction?: string;
  volume: number;
  muted?: boolean;
  fadeInMs?: number;
  fadeOutMs?: number;
  offsetMs?: number;
  asset?: string;
  name?: string;
  preset?: string;
  color?: string;
  size?: number;
  position?: string;
  font?: string;
};
export type TimelineState = {
  frames: Picture[];
  audio: { narratorVoice: string; characterVoices: Record<string, string>; edit: { tracks: Span[] } };
};
export type Slice = { id: string; kind: TrackKind; startMs: number; durationMs: number; picture?: Picture; span?: Span };
export type Scope = { projectId: string; revisionId: string; nodeId: string };
export type Option = { label: string; value: string };
