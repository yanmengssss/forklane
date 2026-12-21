import { useState } from "react";
import { PanelRightOpen, PanelRightClose, Copy, FolderClock, Plug, FileText } from "lucide-react";
import { Button } from "../../../components/ui";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "../../../components/ui/accordion";
import { CHAT_AGENT_LABELS } from "../enum/assistant";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../../components/ui/tabs";
import { message } from "../../../components/message";
import { AssistantPanel } from "./AssistantPanel";
import { DeliverableCard } from "./DeliverableCard";
import { ProductionProgressCard } from "./ProductionProgressCard";
import {
  CREATIVE_TAB,
  CREATIVE_TAB_LABEL,
  PROJECT_EVENT_LABEL,
  DELIVERABLE_SOURCE_LABEL,
} from "../enum/creative";
import type { useCreativeData } from "../utils/useCreativeData";

type Props = React.ComponentProps<typeof AssistantPanel> & {
  creative: ReturnType<typeof useCreativeData>;
  onConnections: () => void;
  onManageProject: () => void;
};

// CreativeWorkspacePanel presents project documents and external changes with optional legacy chat.
export function CreativeWorkspacePanel({
  onConnections,
  onManageProject,
  creative,
  ...assistant
}: Props) {
  const [collapsed, setCollapsed] = useState(() => window.matchMedia("(max-width: 760px)").matches);
  const { deliverables, events } = creative;
  const context = assistant.selected
    ? `作品 ${assistant.project.id}，节点 ${assistant.selected}（${assistant.scene?.title || ""}）`
    : `作品 ${assistant.project.id}（${assistant.project.title}）`;

  // CopyContext copies a stable project reference for an AI conversation.
  async function copyContext() {
    try {
      await navigator.clipboard.writeText(
        `请通过 Forklane MCP 读取${context}的最新内容，再开始创作。`,
      );
      message.success("作品引用已复制，可粘贴到 AI 客户端");
    } catch {
      message.error("无法自动复制，请手动复制作品 ID");
    }
  }

  if (collapsed)
    return (
      <aside className="creative-dock is-collapsed" aria-label="创作资料已收起">
        <Button
          variant="ghost"
          aria-label="展开创作资料"
          title="展开创作资料"
          onClick={() => setCollapsed(false)}
        >
          <PanelRightOpen size={18} />
        </Button>
      </aside>
    );

  return (
    <aside className="creative-dock" aria-label="创作资料与变更记录">
      <Tabs defaultValue={CREATIVE_TAB.MATERIALS} className="min-h-0 flex-1 gap-0">
        <header>
          <TabsList variant="line" aria-label="创作内容类别">
            {Object.entries(CREATIVE_TAB_LABEL).map(([value, label]) => (
              <TabsTrigger key={value} value={value}>
                {label}
              </TabsTrigger>
            ))}
          </TabsList>
          <Button
            variant="ghost"
            aria-label="收起创作资料"
            title="收起创作资料"
            onClick={() => setCollapsed(true)}
          >
            <PanelRightClose size={18} />
          </Button>
        </header>
        <TabsContent value={CREATIVE_TAB.MATERIALS} className="creative-scroll">
          {assistant.project.revisionId && (
            <ProductionProgressCard
              project={assistant.project}
              deliverables={deliverables}
              mediaByNode={assistant.mediaByNode}
              selectedNodeId={assistant.selected}
            />
          )}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2>
              项目文档 <span>{deliverables.length}</span>
            </h2>
            {assistant.project.revisionId && (
              <Button
                size="sm"
                variant="ghost"
                className="reference"
                title={`作品 ID：${assistant.project.id}`}
                onClick={copyContext}
              >
                <Copy />
                {assistant.selected ? "复制片段引用" : "复制作品引用"}
              </Button>
            )}
          </div>
          {!deliverables.length && (
            <p className="mt-4 text-sm leading-6 text-muted-foreground">
              {assistant.project.revisionId
                ? "连接 MCP 后，提交的故事策划、剧本和分镜会显示在这里。"
                : "创建作品后，可以在这里查看剧本、分镜和制作进度。"}
            </p>
          )}
          <Accordion type="multiple" className="documents">
            {deliverables.map((item) => (
              <AccordionItem key={item.id} value={item.id}>
                <AccordionTrigger>
                  <FileText size={18} className="text-muted-foreground" />
                  <span className="min-w-0 flex-1 break-words">
                    {(typeof item.content.title === "string" && item.content.title.trim()) ||
                      CHAT_AGENT_LABELS[item.kind] ||
                      "创作资料"}
                    {item.outdated && (
                      <span className="ml-2 text-xs text-primary">历史版本 · 待复核</span>
                    )}
                    <small className="mt-1 block text-xs font-normal text-muted-foreground">
                      {CHAT_AGENT_LABELS[item.kind] || "文档"} ·{" "}
                      {DELIVERABLE_SOURCE_LABEL[item.source] || "创作提交"} ·{" "}
                      <time dateTime={item.createdAt}>
                        {new Date(item.createdAt).toLocaleString("zh-CN", {
                          dateStyle: "short",
                          timeStyle: "short",
                        })}
                      </time>
                    </small>
                  </span>
                </AccordionTrigger>
                <AccordionContent>
                  <DeliverableCard role={item.kind} value={item.content} />
                </AccordionContent>
              </AccordionItem>
            ))}
          </Accordion>
          {assistant.project.revisionId && (
            <p className="mt-4 text-xs break-all text-muted-foreground">
              作品 ID　{assistant.project.id}
            </p>
          )}
        </TabsContent>
        <TabsContent value={CREATIVE_TAB.CHANGES} className="creative-scroll">
          {!events.length && <p className="text-sm text-muted-foreground">还没有作品变更。</p>}
          <ol>
            {[...events].reverse().map((event) => (
              <li key={event.sequence} className="border-b py-3">
                <p className="text-sm">{PROJECT_EVENT_LABEL[event.type] || "作品已更新"}</p>
                <time
                  className="mt-1 block text-xs text-muted-foreground"
                  dateTime={event.createdAt}
                >
                  {new Date(event.createdAt).toLocaleString()}
                </time>
              </li>
            ))}
          </ol>
        </TabsContent>
        <TabsContent
          value={CREATIVE_TAB.LEGACY}
          className="legacy-chat-container min-h-0 overflow-hidden"
        >
          <AssistantPanel {...assistant} />
        </TabsContent>
      </Tabs>
      <footer>
        <Button variant="ghost" onClick={onManageProject}>
          <FolderClock />
          工程与版本
        </Button>
        <Button variant="ghost" onClick={onConnections}>
          <Plug />
          MCP 连接
        </Button>
      </footer>
    </aside>
  );
}
