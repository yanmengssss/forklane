import React from "react";
import { ArrowUp, Film, Images, Layers, Palette } from "lucide-react";
import { Button, Textarea } from "../../../components/ui";
import { Button as CompactButton } from "../../../components/ui/button";
import { Label } from "../../../components/ui/label";

// AssistantComposer collects and submits a story request with Enter support.
export function AssistantComposer({
  sceneTitle,
  context,
  draft,
  setDraft,
  busy,
  onSubmit,
  onGenerate,
  onGenerateAssets,
  onGenerateVideo,
  canGenerate,
  canGenerateVideo,
  inputRef,
}: {
  sceneTitle?: string;
  context: string;
  draft: string;
  setDraft: (value: string) => void;
  busy: boolean;
  onSubmit: (event: React.FormEvent<HTMLFormElement>) => unknown;
  onGenerate: () => unknown;
  onGenerateAssets: () => unknown;
  onGenerateVideo: () => unknown;
  canGenerate: boolean;
  canGenerateVideo: boolean;
  inputRef: React.RefObject<HTMLTextAreaElement | null>;
}) {
  // HandleInputKey submits Enter without interrupting composition or Shift Enter.
  function handleInputKey(event: React.KeyboardEvent<HTMLTextAreaElement>) {
    if (
      event.key === "Enter" &&
      !event.shiftKey &&
      !event.nativeEvent.isComposing &&
      event.keyCode !== 229
    ) {
      event.preventDefault();
      event.currentTarget.form?.requestSubmit();
    }
  }

  return (
    <form className="assistant-composer" onSubmit={onSubmit}>
      <div className="mb-2.5 flex items-center gap-2.5">
        <span className="text-[10px] font-medium tracking-wide text-[#aeb9d8]">快捷生成</span>
        <div className="flex items-center gap-2">
          <CompactButton type="button" variant="ghost" size="icon-sm" className="size-7 rounded-full border border-[#a99bff35] bg-[#a99bff12] text-[#d4c6ff] hover:border-[#a99bff70] hover:bg-[#a99bff2d] hover:text-white" aria-label={sceneTitle ? "生成当前片段所需资产" : "生成全作品资产"} title="生成可复用的人物、场景和物品资产" disabled={busy || !canGenerate} onClick={onGenerateAssets}><Palette size={14} /></CompactButton>
          <CompactButton
            type="button"
            variant="ghost"
            size="icon-sm"
            className="size-7 rounded-full border border-[#a99bff35] bg-[#a99bff12] text-[#d4c6ff] hover:border-[#a99bff70] hover:bg-[#a99bff2d] hover:text-white"
            aria-label={sceneTitle ? "生成当前片段分镜图" : "生成全作品分镜图"}
            title={sceneTitle ? "生成当前片段分镜图" : "生成全作品分镜图"}
            disabled={busy || !canGenerate}
            onClick={onGenerate}
          >
            <Images size={14} />
          </CompactButton>
          <CompactButton
            type="button"
            variant="ghost"
            size="icon-sm"
            className="size-7 rounded-full border border-[#a99bff35] bg-[#a99bff12] text-[#d4c6ff] hover:border-[#a99bff70] hover:bg-[#a99bff2d] hover:text-white"
            aria-label={sceneTitle ? "生成当前片段视频" : "生成全作品视频"}
            title={canGenerateVideo ? "用已完成的分镜图片合成节点视频" : "所选范围内每个节点至少需要两张已完成的分镜图"}
            disabled={busy || !canGenerateVideo}
            onClick={onGenerateVideo}
          >
            <Film size={14} />
          </CompactButton>
        </div>
      </div>
      <div className="composer-context">
        <Layers size={12} />
        <span title={context}>
          {sceneTitle ? "当前片段：" : "作用范围："}
          {context}
        </span>
      </div>
      <Label className="sr-only" htmlFor="assistant-input">
        发给星语的消息
      </Label>
      <div className="rounded-xl bg-[#18223f] p-2 transition-colors focus-within:bg-[#1c2949] focus-within:ring-1 focus-within:ring-[#a99bff55]">
        <Textarea
          id="assistant-input"
          ref={inputRef}
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={handleInputKey}
          placeholder={
            sceneTitle ? "想怎么调整这个片段？" : "描述你想生成或修改的故事…"
          }
          rows={3}
          maxLength={4000}
          className="!min-h-20 !resize-none !border-0 !bg-transparent !px-2 !py-2 !text-[13px] !leading-5 !text-[#f4f2ff] !shadow-none placeholder:!text-[#a5b0cb] focus-visible:!border-0 focus-visible:!ring-0 dark:!bg-transparent"
        />
        <div className="composer-footer !mt-0 px-1 pb-0.5">
          <small>Enter 发送 · Shift + Enter 换行</small>
          <Button
            type="submit"
            variant="primary"
            aria-label="发送消息"
            disabled={!draft.trim() || busy}
          >
            <ArrowUp size={17} />
          </Button>
        </div>
      </div>
    </form>
  );
}
