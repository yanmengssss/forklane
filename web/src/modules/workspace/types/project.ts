export interface Choice {
  id?: string;
  text: string;
  next: string;
  detail?: string;
  requires?: Record<string, number>;
  effect?: Record<string, number>;
}

export interface Scene {
  title: string;
  chapter?: string;
  lines?: string[];
  shots?: unknown[];
  choices?: Choice[];
  ending?: string;
  poster?: string;
}

export type Story = Record<string, Scene>;
export type Positions = Record<string, { x: number; y: number }>;

export interface Project {
  id: string;
  title: string;
  theme: string;
  style: string;
  mode: string;
  story: Story;
  positions: Positions;
  revisionId?: string;
  layoutVersion?: number;
  eventCursor?: string;
}
