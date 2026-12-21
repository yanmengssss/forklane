import type { Project } from "./project";

export interface ProjectSummary {
  id: string;
  title: string;
}

export interface ImageAsset {
  key: string;
  url: string;
}

export interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
  runId: string;
  restorable?: boolean;
  context?: { nodeId?: string; title?: string };
}

export interface SceneProposal {
  baseRevisionId: string;
  nodeId: string;
  title?: string;
  lines?: string[];
  choiceTexts?: { id: string; text: string }[];
}

export interface VideoAudio {
  edit?: { tracks: import("./timeline").Span[] };
  mood?: string;
  ambience?: string;
  narratorVoice?: string;
  characterVoices?: Record<string, string>;
  bgmVolume?: number;
  ambienceVolume?: number;
  bgmMuted?: boolean;
  ambienceMuted?: boolean;
}

export interface VideoFrameInput {
  clipId?: string;
  durationMs?: number;
  motion?: string;
  transition?: string;
  imageJobId: string;
  shotId?: string;
  subtitle?: string;
  durationSeconds: number;
  speaker?: string;
  voice?: string;
  rate?: string;
  pitch?: string;
  pauseAfterMs?: number;
  volume?: number;
  hideSubtitle?: boolean;
}

export interface ChatJob {
  id: string;
  projectId: string;
  conversationId: string;
  inputRevisionId: string;
  effectiveRevisionId?: string;
  outdated?: boolean;
  kind: string;
  status: string;
  input?: { content?: string; context?: { task?: string; scope?: string; nodeId?: string }; mode?: string; prompt?: string; sourceJobId?: string; batchId?: string; assetId?: string; assetKind?: string; assetName?: string; nodeId?: string; shotId?: string; subtitle?: string; durationSeconds?: number; referenceAssetIds?: string[]; referenceImageJobIds?: string[]; imageJobIds?: string[]; frames?: VideoFrameInput[]; audio?: VideoAudio };
  createdAt: string;
  updatedAt: string;
  error?: string;
  result?: {
    proposal?: SceneProposal | null;
    appliedRevisionId?: string;
    deliverable?: Record<string, unknown> | null;
    roleSkill?: string;
    mediaJobs?: { id: string; kind: string; status: string }[];
    fileUrl?: string;
    mediaType?: string;
    origin?: "imported" | "generated";
    simulated?: boolean;
    usesSimulatedImages?: boolean;
    captionsBurned?: boolean;
  };
}

export interface AssetImageLink {
  imageJobId: string;
  assetId: string;
  kind: "character" | "location" | "prop" | "unclassified";
  name: string;
  prompt: string;
}

export interface RunProgress {
  status: string;
  startedAt: string;
  endedAt?: string;
  draft?: string;
  failure?: string;
  items: { sequence: number; type: string; label: string; at: string }[];
}

export type ProjectResponse = { project: Project };
