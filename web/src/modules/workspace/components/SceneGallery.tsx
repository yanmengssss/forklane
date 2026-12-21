import { Flag, GitFork, Image, Play, Video } from "lucide-react";
import { Button } from "../../../components/ui";
import { useImageUrl } from "../utils/useImageUrl";
import type { StoryFlowNode } from "./StoryNode";

type Props = {
  nodes: StoryFlowNode[];
  onPlay: (id: string) => void;
};

// SceneGallery presents the project's existing scenes in story order.
export function SceneGallery({ nodes, onPlay }: Props) {
  if (!nodes.length)
    return (
      <p className="gallery-empty" role="status">
        没有匹配的片段
      </p>
    );
  return (
    <ol className="scene-grid">
      {nodes.map((node) => (
        <SceneTile key={node.id} node={node} onPlay={onPlay} />
      ))}
    </ol>
  );
}

// SceneTile opens the inspector or starts a playtest without modifying the graph.
function SceneTile({ node, onPlay }: { node: StoryFlowNode; onPlay: Props["onPlay"] }) {
  const { id, data, selected } = node;
  const { scene, number, generatedPosterUrl, imageCount, hasVideo } = data;
  const poster = useImageUrl(scene.poster) || generatedPosterUrl;
  return (
    <li className="scene-tile">
      <Button
        variant="ghost"
        className="scene-open"
        aria-label={`编辑 ${scene.title}`}
        aria-pressed={selected}
        onClick={() => data.onEdit(id)}
      >
        <span className="scene-frame">
          {poster ? (
            <img loading="lazy" src={poster} alt="" />
          ) : (
            <span className="cover-placeholder">
              <Image size={24} />
              暂无画面
            </span>
          )}
          <span className="scene-index">{String(number).padStart(2, "0")}</span>
          {(!!imageCount || hasVideo) && (
            <span className="scene-media">
              {hasVideo && <Video aria-label="已生成视频" />}
              {!!imageCount && `${imageCount} 镜头`}
            </span>
          )}
        </span>
        <strong title={scene.title}>{scene.title}</strong>
        <span className="scene-meta">
          <span className="truncate">{scene.chapter || (id === "start" ? "开场" : "未分章")}</span>
          {scene.ending ? (
            <>
              <Flag />
              结局
            </>
          ) : (
            <>
              <GitFork />
              {scene.choices?.length || 0} 个选择
            </>
          )}
        </span>
      </Button>
      <Button
        variant="ghost"
        className="scene-play"
        aria-label={`从「${scene.title}」试玩`}
        title="从这里试玩"
        onClick={() => onPlay(id)}
      >
        <Play />
      </Button>
    </li>
  );
}
