import React from "react";
import { Handle, Position } from "@xyflow/react";
import { Film, Flag, GitBranch, Image } from "lucide-react";
import { Button } from "../../../components/ui";
import { Card } from "../../../components/ui/card";
import { NODE_KIND, NODE_KIND_LABEL } from "../enum/workspace";
import { useImageUrl } from "../utils/useImageUrl";
import type { NodeProps } from "@xyflow/react";
import type { Scene } from "../types/project";

export type StoryNodeData = {
  scene: Scene;
  number: number;
  onEdit: (id: string) => void;
  generatedPosterUrl?: string;
  imageCount?: number;
  hasVideo?: boolean;
};
export type StoryFlowNode = import("@xyflow/react").Node<StoryNodeData, "story">;

// StoryNode displays a playable scene and a separate connection port for each choice.
export function StoryNode({ id, data, selected }: NodeProps<StoryFlowNode>) {
  const { scene, number, onEdit } = data;
  const kind = scene.ending ? NODE_KIND.ENDING : NODE_KIND.STORY;
  const uploadedPosterUrl = useImageUrl(scene.poster);
  const posterUrl = uploadedPosterUrl || data.generatedPosterUrl;
  return (
    <Card
      role="article"
      title={scene.title}
      className={`story-node gap-0 p-0 ${selected ? "is-selected" : ""} ${scene.ending ? "is-ending" : ""}`}
    >
      {id !== "start" && <Handle type="target" position={Position.Left} />}
      <div className="node-caption">
        <span>
          {scene.ending ? <Flag size={13} /> : <Film size={13} />} {NODE_KIND_LABEL[kind]}
        </span>
        <span>{String(number).padStart(2, "0")}</span>
      </div>
      <Button
        className="node-cover nodrag"
        aria-label={`编辑 ${scene.title}`}
        onClick={() => onEdit(id)}
      >
        {posterUrl ? (
          <img src={posterUrl} alt="" />
        ) : (
          <div className="cover-placeholder">
            <Image size={30} />
            <span>暂无画面</span>
          </div>
        )}
      </Button>
      <div className="node-body">
        {(!!data.imageCount || data.hasVideo) && (
          <small>
            {data.imageCount || 0} 张镜头图{data.hasVideo ? " · 视频已生成" : ""}
          </small>
        )}
        <small>{scene.chapter}</small>
        <h3>{scene.title}</h3>
        <p>{scene.lines?.[0]}</p>
      </div>
      <div className="node-choices">
        {(scene.choices || []).map((choice, index) => (
          <div className="node-choice" key={index}>
            <GitBranch size={12} />
            <span>{choice.text}</span>
            <b>{index + 1}</b>
            <Handle
              type="source"
              position={Position.Right}
              id={`choice-${index}`}
              style={{ top: "50%" }}
            />
          </div>
        ))}
      </div>
    </Card>
  );
}
