import { ArrowUpRight, Palette, Sparkles } from "lucide-react";
import { Card } from "../../../components/ui/card";
import { Button } from "../../../components/ui/button";

type ProjectOverviewCardProps = {
  title: string;
  decisionNodes: number;
  nodes: number;
  endings: number;
  onShowAssets: () => void;
};

// ProjectOverviewCard summarizes the current story and opens its art assets.
export function ProjectOverviewCard({
  title,
  decisionNodes,
  nodes,
  endings,
  onShowAssets,
}: ProjectOverviewCardProps) {
  return (
    <Card className="canvas-overview">
      <div className="canvas-overview__heading">
        <span className="canvas-overview__eyebrow">
          <Sparkles size={13} aria-hidden="true" /> 当前作品
        </span>
        <h1 title={title}>{title}</h1>
      </div>
      <div className="canvas-overview__stats" aria-label="作品统计">
        <div>
          <strong>{decisionNodes}</strong>
          <span>可选节点</span>
        </div>
        <div>
          <strong>{nodes}</strong>
          <span>剧情片段</span>
        </div>
        <div>
          <strong>{endings}</strong>
          <span>故事结局</span>
        </div>
      </div>
      <Button
        type="button"
        variant="ghost"
        className="canvas-overview__assets"
        onClick={onShowAssets}
      >
        <span><Palette size={16} aria-hidden="true" /> 美术资产</span>
        <ArrowUpRight size={16} aria-hidden="true" />
      </Button>
    </Card>
  );
}
