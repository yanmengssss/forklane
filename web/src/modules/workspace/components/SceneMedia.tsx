import { Image } from "lucide-react";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "../../../components/ui/accordion";
import { useImageUrl } from "../utils/useImageUrl";
import type { Scene } from "../types/project";
import type { NodeMedia } from "../utils/projectMedia";
import { SceneImageField } from "./SceneImageField";
import { ShotGallery } from "./ShotGallery";
import { NodeVideoAction } from "./NodeVideoAction";

type Props = {
  projectId: string;
  revisionId?: string;
  nodeId: string;
  scene: Scene;
  media?: NodeMedia;
  onUploaded: (key: string) => void;
};

// SceneMedia keeps the preview and editing actions visible above the optional shot list.
export function SceneMedia({ projectId, revisionId, nodeId, scene, media, onUploaded }: Props) {
  const poster = useImageUrl(scene.poster) || media?.posterUrl;
  const shots = media?.shots || [];
  return (
    <>
      <div className="inspector-preview">
        {media?.videoUrl ? (
          <video
            poster={poster}
            src={media.videoUrl}
            controls
            playsInline
            preload="none"
            aria-label={`${scene.title}的视频`}
            className="size-full bg-black"
          />
        ) : poster ? (
          <img src={poster} alt={scene.title} />
        ) : (
          <div className="cover-placeholder">
            <Image />
            暂无画面
          </div>
        )}
      </div>
      <div className="inspector-media">
        {media?.videoOutdated && <small>分镜已更新，请重新合成视频。</small>}
        {media?.outdated && <small>正在使用之前版本的素材，请核对是否符合当前剧情。</small>}
        <NodeVideoAction
          projectId={projectId}
          revisionId={revisionId}
          nodeId={nodeId}
          sceneTitle={scene.title}
          lines={scene.lines || []}
          media={media}
        />
        <Accordion type="single" collapsible>
          <AccordionItem value="media">
            <AccordionTrigger>
              {shots.length ? `分镜图片（${shots.length}）与封面` : "自定义封面"}
            </AccordionTrigger>
            <AccordionContent>
              <SceneImageField onUploaded={onUploaded} />
              {shots.length > 0 && (
                <ShotGallery title={scene.title} shots={shots} projectId={projectId} />
              )}
            </AccordionContent>
          </AccordionItem>
        </Accordion>
      </div>
    </>
  );
}
