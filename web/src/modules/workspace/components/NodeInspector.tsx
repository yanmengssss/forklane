import React, { useState } from "react";
import { X, Play, Plus, Trash2, ChevronRight, Image } from "lucide-react";
import { Button, Input, Textarea } from "../../../components/ui";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../../../components/ui/select";
import { Label } from "../../../components/ui/label";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "../../../components/ui/tabs";
import { useImageUrl } from "../utils/useImageUrl";
import type { Choice, Scene, Story } from "../types/project";
import { SceneImageField } from "./SceneImageField";
import { ShotGallery } from "./ShotGallery";
import type { NodeMedia } from "../utils/projectMedia";
import {
  EDITOR_TAB,
  EDITOR_TAB_LABEL,
  NODE_KIND,
  NODE_KIND_LABEL,
} from "../enum/workspace";

// NodeInspector edits the selected scene and its branching choices.
export function NodeInspector({
  id,
  projectId,
  scene,
  story,
  onChange,
  onClose,
  onPlay,
  onAddBranch,
  onDelete,
  media,
}: {
  id: string;
  projectId: string;
  scene: Scene;
  story: Story;
  onChange: (patch: Partial<Scene>) => void;
  onClose: () => void;
  onPlay: () => void;
  onAddBranch: () => void;
  onDelete: () => void;
  media?: NodeMedia;
}) {
  const [tab, setTab] = useState<keyof typeof EDITOR_TAB_LABEL>(
    EDITOR_TAB.SCRIPT,
  );
  const uploadedPosterUrl = useImageUrl(scene.poster);
  const posterUrl = uploadedPosterUrl || media?.posterUrl;
  // UpdateChoice changes one selected option without replacing sibling options.
  function updateChoice(index: number, patch: Partial<Choice>) {
    onChange({
      choices: (scene.choices || []).map((choice, item) =>
        item === index ? { ...choice, ...patch } : choice,
      ),
    });
  }
  return (
    <aside className="inspector" aria-label="剧情编辑">
      <header>
        <div>
          <h2>片段详情</h2>
        </div>
        <Button variant="ghost" aria-label="关闭片段详情" onClick={onClose}>
          <X size={18} />
        </Button>
      </header>
      <div className="inspector-preview">
        {media?.videoUrl && <video src={media.videoUrl} controls preload="metadata" aria-label={`${scene.title}的视频`} className="aspect-video w-full rounded-md bg-black" />}
        {posterUrl ? (
          <img src={posterUrl} alt={scene.title} />
        ) : (
          <div className="cover-placeholder">
            <Image size={28} />
            <span>暂无画面</span>
          </div>
        )}
        {!!media?.imageCount && <small>已生成 {media.imageCount} 张镜头图片</small>}
        {media?.videoOutdated && <small>分镜图片已更新，当前视频仍使用旧图片；请重新生成节点视频。</small>}
      </div>
      <Tabs
        value={tab}
        onValueChange={(value) =>
          setTab(value as keyof typeof EDITOR_TAB_LABEL)
        }
        className="min-h-0 flex-1 gap-0"
      >
        <div className="inspector-actions">
          <TabsList
            className="inspector-tabs h-auto! rounded-none! bg-transparent!"
            aria-label="片段编辑类别"
          >
            {Object.entries(EDITOR_TAB_LABEL).map(([value, label]) => (
              <TabsTrigger
                key={value}
                value={value}
                className="ui-button !bg-transparent text-[#aeb9d8] data-active:!bg-[#a99bff2b] data-active:!text-[#eee2ff]"
              >
                {label}
              </TabsTrigger>
            ))}
          </TabsList>
          <Button className="inspector-play" onClick={onPlay}>
            <Play size={13} />
            从这里试玩
          </Button>
        </div>
        <TabsContent
          value={tab}
          className="inspector-content min-h-0"
          aria-label={EDITOR_TAB_LABEL[tab]}
        >
          <ShotGallery title={scene.title} shots={media?.shots || []} projectId={projectId} />
          <SceneImageField onUploaded={(key) => onChange({ poster: key })} />
          {tab === EDITOR_TAB.SCRIPT && (
            <>
              <Label>
                片段名称
                <Input
                  value={scene.title}
                  onChange={(event) => onChange({ title: event.target.value })}
                />
              </Label>
              <Label>
                节点类型
                <Select
                  value={scene.ending ? NODE_KIND.ENDING : NODE_KIND.STORY}
                  onValueChange={(value) =>
                    onChange(
                      value === NODE_KIND.ENDING
                        ? { ending: id, choices: [] }
                        : { ending: undefined },
                    )
                  }
                >
                  <SelectTrigger
                    className="w-full border-0 bg-[#111b36] text-[#f4f2ff]"
                    aria-label="节点类型"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent className="bg-[#17213d] text-[#f4f2ff]">
                    {Object.entries(NODE_KIND_LABEL).map(([value, label]) => (
                      <SelectItem key={value} value={value}>
                        {label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Label>
              <Label>
                章节
                <Input
                  value={scene.chapter || ""}
                  onChange={(event) =>
                    onChange({ chapter: event.target.value })
                  }
                />
              </Label>
              <Label>
                旁白 / 剧情
                <Textarea
                  rows={11}
                  value={(scene.lines || []).join("\n")}
                  onChange={(event) =>
                    onChange({ lines: event.target.value.split("\n") })
                  }
                />
              </Label>
            </>
          )}
          {tab === EDITOR_TAB.CHOICES && (
            <>
              <div className="section-label">
                剧情走向 <span>{scene.choices?.length || 0} 个选项</span>
              </div>
              {(scene.choices || []).map((choice, index) => (
                <div className="choice-editor" key={index}>
                  <div className="section-label">
                    选择 {index + 1}
                    <Button
                      variant="ghost"
                      aria-label={`删除选择 ${index + 1}`}
                      onClick={() =>
                        onChange({
                          choices: (scene.choices || []).filter(
                            (_, item) => item !== index,
                          ),
                        })
                      }
                    >
                      <Trash2 size={14} />
                    </Button>
                  </div>
                  <Label>
                    选项文字
                    <Input
                      value={choice.text}
                      onChange={(event) =>
                        updateChoice(index, { text: event.target.value })
                      }
                    />
                  </Label>
                  <Label>
                    <span>
                      <ChevronRight size={12} /> 下一段剧情
                    </span>
                    <Select
                      value={choice.next || "__unconnected__"}
                      onValueChange={(value) =>
                        updateChoice(index, {
                          next: value === "__unconnected__" ? "" : value,
                        })
                      }
                    >
                      <SelectTrigger
                        className="w-full border-0 bg-[#111b36] text-[#f4f2ff]"
                        aria-label="下一段剧情"
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent className="bg-[#17213d] text-[#f4f2ff]">
                        <SelectItem value="__unconnected__">
                          尚未连接
                        </SelectItem>
                        {Object.entries(story)
                          .filter(([target]) => target !== id)
                          .map(([target, node]) => (
                            <SelectItem key={target} value={target}>
                              {node.title}
                            </SelectItem>
                          ))}
                      </SelectContent>
                    </Select>
                  </Label>
                  {choice.requires && (
                    <small>
                      前置条件：
                      {Object.entries(choice.requires)
                        .map(([key, value]) => `${key} ≥ ${value}`)
                        .join(" / ")}
                    </small>
                  )}
                </div>
              ))}
              {!scene.ending && (
                <Button className="wide" onClick={onAddBranch}>
                  <Plus size={15} />
                  添加后续分支
                </Button>
              )}
              {scene.ending && (
                <div className="domain-note">
                  这是一个结局节点，没有后续选项。
                </div>
              )}
            </>
          )}
        </TabsContent>
      </Tabs>
      <footer>
        <span>自动保存到服务端</span>
        {id !== "start" && (
          <Button variant="ghost" aria-label="删除当前片段" onClick={onDelete}>
            <Trash2 size={16} />
          </Button>
        )}
      </footer>
    </aside>
  );
}
