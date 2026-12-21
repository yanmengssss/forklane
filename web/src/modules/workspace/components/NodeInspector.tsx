import React, { useEffect, useRef, useState } from "react";
import { X, Play, Plus, Trash2, ChevronRight } from "lucide-react";
import { Button, Input, Textarea } from "../../../components/ui";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../../../components/ui/select";
import { Label } from "../../../components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../../components/ui/tabs";
import { SceneMedia } from "./SceneMedia";
import type { Choice, Scene, Story } from "../types/project";
import type { NodeMedia } from "../utils/projectMedia";
import { EDITOR_TAB, EDITOR_TAB_LABEL, NODE_KIND, NODE_KIND_LABEL } from "../enum/workspace";

// NodeInspector edits the selected scene and its branching choices.
export function NodeInspector({
  id,
  projectId,
  revisionId,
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
  revisionId?: string;
  scene: Scene;
  story: Story;
  onChange: (patch: Partial<Scene>) => void;
  onClose: () => void;
  onPlay: () => void;
  onAddBranch: () => void;
  onDelete: () => void;
  media?: NodeMedia;
}) {
  const [tab, setTab] = useState<keyof typeof EDITOR_TAB_LABEL>(EDITOR_TAB.SCRIPT);
  const closeButton = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const previous = document.activeElement;
    closeButton.current?.focus({ preventScroll: true });
    return () => {
      if (previous instanceof HTMLElement && previous.isConnected)
        previous.focus({ preventScroll: true });
    };
  }, []);
  // UpdateChoice changes one selected option without replacing sibling options.
  function updateChoice(index: number, patch: Partial<Choice>) {
    onChange({
      choices: (scene.choices || []).map((choice, item) =>
        item === index ? { ...choice, ...patch } : choice,
      ),
    });
  }
  return (
    <aside
      className="inspector"
      aria-label="剧情编辑"
      onKeyDown={(event) => {
        if (
          event.key === "Escape" &&
          !event.defaultPrevented &&
          event.currentTarget.contains(event.target as Node)
        )
          onClose();
      }}
    >
      <header>
        <div>
          <h2 className="line-clamp-2 break-all" title={scene.title}>
            {scene.title || "片段详情"}
          </h2>
        </div>
        <Button ref={closeButton} variant="ghost" aria-label="关闭片段详情" onClick={onClose}>
          <X size={18} />
        </Button>
      </header>
      <Tabs
        value={tab}
        onValueChange={(value) => setTab(value as keyof typeof EDITOR_TAB_LABEL)}
        className="min-h-0 flex-1 gap-0"
      >
        <div className="inspector-actions">
          <TabsList
            className="inspector-tabs h-auto! rounded-none! bg-transparent!"
            aria-label="片段编辑类别"
          >
            {Object.entries(EDITOR_TAB_LABEL).map(([value, label]) => (
              <TabsTrigger key={value} value={value} className="ui-button">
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
          {tab === EDITOR_TAB.SCRIPT && (
            <>
              <SceneMedia
                projectId={projectId}
                revisionId={revisionId}
                nodeId={id}
                scene={scene}
                media={media}
                onUploaded={(poster) => onChange({ poster })}
              />
              <Label>
                片段名称
                <Input
                  placeholder="输入片段名称"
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
                    className="w-full border-0 bg-secondary text-foreground"
                    aria-label="节点类型"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent className="bg-card text-foreground">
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
                  placeholder="输入所属章节"
                  value={scene.chapter || ""}
                  onChange={(event) => onChange({ chapter: event.target.value })}
                />
              </Label>
              <Label>
                旁白 / 剧情
                <Textarea
                  placeholder="输入旁白和剧情，每行一段"
                  rows={11}
                  value={(scene.lines || []).join("\n")}
                  onChange={(event) => onChange({ lines: event.target.value.split("\n") })}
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
                          choices: (scene.choices || []).filter((_, item) => item !== index),
                        })
                      }
                    >
                      <Trash2 size={14} />
                    </Button>
                  </div>
                  <Label>
                    选项文字
                    <Input
                      placeholder="输入玩家看到的选项"
                      value={choice.text}
                      onChange={(event) => updateChoice(index, { text: event.target.value })}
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
                        className="w-full border-0 bg-secondary text-foreground"
                        aria-label="下一段剧情"
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent className="bg-card text-foreground">
                        <SelectItem value="__unconnected__">尚未连接</SelectItem>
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
              {scene.ending && <div className="domain-note">这是一个结局节点，没有后续选项。</div>}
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
