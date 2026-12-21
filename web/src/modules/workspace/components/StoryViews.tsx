import { useState, type ReactNode } from "react";
import { ArrowUpRight, GitFork, Images, LayoutGrid, Search, X } from "lucide-react";
import { Button, Input } from "../../../components/ui";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../../components/ui/tabs";
import { STORY_VIEW, STORY_VIEW_LABEL, type StoryView } from "../enum/workspace";
import type { StoryFlowNode } from "./StoryNode";
import { SceneGallery } from "./SceneGallery";

type Props = {
  title: string;
  stats: { nodes: number; decisionNodes: number; endings: number };
  nodes: StoryFlowNode[];
  search: string;
  onSearch: (query: string) => void;
  onFocus: (id: string) => void;
  onPlay: (id: string) => void;
  onShowAssets: () => void;
  children: ReactNode;
};

// StoryViews keeps the same scene selection and search across both project views.
export function StoryViews({
  title,
  stats,
  nodes,
  search,
  onSearch,
  onFocus,
  onPlay,
  onShowAssets,
  children,
}: Props) {
  const [view, setView] = useState<StoryView>(() =>
    stats.nodes > 1 ? STORY_VIEW.GALLERY : STORY_VIEW.GRAPH,
  );
  const query = search.trim().toLowerCase();
  const matches = query
    ? nodes.filter(({ data }) => data.scene.title.toLowerCase().includes(query))
    : nodes;
  const graph = view === STORY_VIEW.GRAPH;

  return (
    <Tabs
      value={view}
      onValueChange={(value) => setView(value as StoryView)}
      className="story-views"
    >
      <div className="view-bar">
        <TabsList variant="line" aria-label="作品视图">
          {Object.entries(STORY_VIEW_LABEL).map(([key, label]) => (
            <TabsTrigger key={key} value={key}>
              {key === STORY_VIEW.GALLERY ? <LayoutGrid /> : <GitFork />}
              {label}
            </TabsTrigger>
          ))}
        </TabsList>
        <Button variant="ghost" className="asset-link" onClick={onShowAssets} aria-label="美术资产">
          <Images />
          <span>美术资产</span>
        </Button>
        <div className="canvas-search">
          <Search size={16} />
          <Input
            aria-label="搜索剧情"
            placeholder="搜索片段名称"
            value={search}
            onKeyDown={(event) => {
              if (event.key === "Escape") onSearch("");
            }}
            onChange={(event) => onSearch(event.target.value)}
          />
          {search && (
            <Button variant="ghost" aria-label="清空搜索" onClick={() => onSearch("")}>
              <X />
            </Button>
          )}
          {graph && query && (
            <div className="search-results">
              {!matches.length && <p role="status">没有匹配的片段</p>}
              {matches.map(({ id, data }) => (
                <Button key={id} variant="ghost" onClick={() => onFocus(id)}>
                  <span className="truncate">{data.scene.title}</span>
                  <ArrowUpRight />
                </Button>
              ))}
            </div>
          )}
        </div>
      </div>
      <div className="view-summary">
        <h1 title={title}>{graph ? "剧情图" : title}</h1>
        <div aria-label="作品统计">
          <span>{stats.nodes} 个片段</span>
          <span>{stats.decisionNodes} 个选择点</span>
          <span>{stats.endings} 个结局</span>
        </div>
      </div>
      <TabsContent value={STORY_VIEW.GALLERY} className="gallery-panel">
        <SceneGallery nodes={matches} onPlay={onPlay} />
      </TabsContent>
      <TabsContent value={STORY_VIEW.GRAPH} className="graph-panel">
        {children}
      </TabsContent>
    </Tabs>
  );
}
