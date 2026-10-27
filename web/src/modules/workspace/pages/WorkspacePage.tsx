import React, { useMemo, useState } from "react";
import { useWorkspace } from "../utils/useWorkspace";
import { useServerProjects } from "../utils/useServerProjects";
import { WorkspaceHeader } from "../components/WorkspaceHeader";
import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  applyNodeChanges,
} from "@xyflow/react";
import { Search, ArrowUpRight } from "lucide-react";
import { Button, Input } from "../../../components/ui";
import { StoryNode } from "../components/StoryNode";
import { ProjectStarter } from "../components/ProjectStarter";
import { NodeInspector } from "../components/NodeInspector";
import { PlaytestDialog } from "../components/PlaytestDialog";
import { CanvasToolbar } from "../components/CanvasToolbar";
import { AssistantPanel } from "../components/AssistantPanel";
import { ArtAssetsDialog } from "../components/ArtAssetsDialog";
import { ProjectOverviewCard } from "../components/ProjectOverviewCard";
import { TaskCenterSheet } from "../components/TaskCenterSheet";
import type { SessionUser } from "../../auth/api/session";
import type { Edge } from "@xyflow/react";
import type { StoryFlowNode } from "../components/StoryNode";
import { createDraftProject, computePositions } from "../utils/story";
import { useProjectMedia } from "../utils/useProjectMedia";
import { projectMedia } from "../utils/projectMedia";
import { createExport, exportFileUrl, type ProjectExport } from "../api/exports";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { Dialog } from "../../../components/ui";

const nodeTypes = { story: StoryNode };

// WorkspacePage coordinates server projects, scene editing and playable preview.
export function WorkspacePage({
  user,
  onLogout,
}: {
  user: SessionUser;
  onLogout: () => Promise<void>;
}) {
  const [assetsOpen, setAssetsOpen] = useState(false);
  const [taskCenterOpen, setTaskCenterOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [completedExport, setCompletedExport] = useState<{ projectId: string; file: ProjectExport } | null>(null);
  const {
    project,
    setProject,
    selected,
    setSelected,
    nodes,
    setNodes,
    playId,
    setPlayId,
    search,
    setSearch,
    history,
    future,
    flow,
    stats,
    isEmpty,
    scene,
    edges,
    commit,
    fit,
    openProject: openWorkspace,
    updateScene,
    connect,
    addScene,
    deleteScene,
    undo,
    redo,
    focusScene,
  } = useWorkspace();
  const server = useServerProjects(project, setProject, openWorkspace, commit);
  const mediaJobs = useProjectMedia(project.id, project.revisionId);
  const mediaByNode = useMemo(() => projectMedia(project.id, project.revisionId, mediaJobs), [project.id, project.revisionId, mediaJobs]);
  const displayNodes = useMemo(() => nodes.map((node) => ({ ...node, data: {
    ...node.data,
    generatedPosterUrl: mediaByNode[node.id]?.posterUrl,
    imageCount: mediaByNode[node.id]?.imageCount,
    hasVideo: !!mediaByNode[node.id]?.videoUrl,
  } })), [nodes, mediaByNode]);

  // SignOut saves pending edits before ending the authenticated session.
  async function signOut() {
    if (await server.save()) await onLogout();
  }
  // ExportProject saves current edits before creating a fixed single-file player.
  async function exportProject() {
    if (exporting) return;
    if (!(await server.save())) {
      message.warning("请等待作品保存完成后重试导出");
      return;
    }
    setExporting(true);
    try {
      const snapshot = server.savedSnapshot();
      if (!snapshot) throw new Error("作品尚未保存");
      if (!snapshot.revisionId) throw new Error("作品尚未保存");
      const file = await createExport(snapshot.id, snapshot.revisionId);
      setCompletedExport({ projectId: snapshot.id, file });
      message.success("HTML 导出完成");
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setExporting(false);
    }
  }
  return (
    <div className="workspace">
      <WorkspaceHeader
        project={project}
        server={server}
        onNew={server.startNew}
        onOpenTaskCenter={() => setTaskCenterOpen(true)}
        onExport={exportProject}
        exporting={exporting}
        user={user}
        onLogout={signOut}
        isEmpty={isEmpty}
        onPlay={() =>
          setPlayId(
            project.story.start ? "start" : Object.keys(project.story)[0],
          )
        }
      />
      <div className="workspace-body">
        <main className="canvas-main">
          <ReactFlow<StoryFlowNode, Edge>
            nodes={displayNodes}
            edges={edges}
            nodeTypes={nodeTypes}
            onInit={(instance) => {
              flow.current = instance;
              fit();
            }}
            onNodesChange={(changes) =>
              setNodes((current) => applyNodeChanges(changes, current))
            }
            onNodeClick={(_, node) => setSelected(node.id)}
            onPaneClick={() => setSelected(null)}
            onNodeDragStop={(_, node) =>
              commit({
                ...project,
                positions: { ...project.positions, [node.id]: node.position },
              })
            }
            onConnect={connect}
            deleteKeyCode={null}
            minZoom={0.15}
            maxZoom={1.5}
            fitView
            proOptions={{ hideAttribution: true }}
          >
            <Background color="#55618e" gap={24} size={1} />
            {!isEmpty && (
              <>
                <Controls showInteractive={false} />
                <MiniMap
                  pannable
                  zoomable
                  nodeColor="#a8c6db"
                  maskColor="rgba(240,243,247,.7)"
                />
              </>
            )}
          </ReactFlow>
          {isEmpty ? (
            <ProjectStarter
              onCreate={(theme, style) =>
                server.create(createDraftProject(theme, style))
              }
            />
          ) : (
            <>
              <ProjectOverviewCard
                title={project.title}
                decisionNodes={stats.decisionNodes}
                nodes={stats.nodes}
                endings={stats.endings}
                onShowAssets={() => setAssetsOpen(true)}
              />
              <div className="canvas-search">
                <Search size={15} />
                <Input
                  aria-label="搜索剧情"
                  placeholder="搜索剧情片段"
                  value={search}
                  onChange={(event) => setSearch(event.target.value)}
                />
                {search && (
                  <div className="search-results">
                    {Object.entries(project.story)
                      .filter(([, value]) => value.title.includes(search))
                      .map(([id, value]) => (
                        <Button
                          key={id}
                          variant="ghost"
                          onClick={() => focusScene(id)}
                        >
                          {value.title}
                          <ArrowUpRight size={13} />
                        </Button>
                      ))}
                  </div>
                )}
              </div>
              <CanvasToolbar
                onAdd={() => addScene()}
                onUndo={undo}
                onRedo={redo}
                canUndo={!!history.length}
                canRedo={!!future.length}
                onFit={fit}
                onLayout={() => {
                  commit({
                    ...project,
                    positions: computePositions(project.story),
                  });
                  fit();
                }}
              />
            </>
          )}
          {scene && selected && (
            <NodeInspector
              key={selected}
              id={selected}
              projectId={project.id}
              scene={scene}
              story={project.story}
              onChange={updateScene}
              onClose={() => setSelected(null)}
              onPlay={() => setPlayId(selected)}
              media={mediaByNode[selected]}
              onAddBranch={() => addScene(true)}
              onDelete={deleteScene}
            />
          )}
        </main>
        <AssistantPanel
          mediaByNode={mediaByNode}
          scene={scene}
          selected={selected}
          project={project}
          onApplyProposal={server.applyProposal}
          onStoryApplied={server.refreshFromGeneration}
          onRestoreMessage={server.restoreToMessage}
          onBeforeSend={server.save}
          onOpenTaskCenter={() => setTaskCenterOpen(true)}
        />
      </div>
      {playId && project.story[playId] && (
        <PlaytestDialog
          story={project.story}
          startId={playId}
          onClose={() => setPlayId(null)}
          mediaByNode={mediaByNode}
        />
      )}
      <ArtAssetsDialog
        project={project}
        open={assetsOpen}
        onOpenChange={setAssetsOpen}
      />
      <TaskCenterSheet
        project={project}
        open={taskCenterOpen}
        onOpenChange={setTaskCenterOpen}
      />
      {completedExport && (
        <Dialog title="导出完成" onClose={() => setCompletedExport(null)}>
          <div className="flex flex-wrap gap-3 p-5">
            <Button asChild variant="primary">
              <a href={exportFileUrl(completedExport.projectId, completedExport.file.id)} target="_blank" rel="noopener noreferrer">打开作品</a>
            </Button>
            <Button asChild>
              <a href={exportFileUrl(completedExport.projectId, completedExport.file.id, true)}>下载 HTML</a>
            </Button>
          </div>
        </Dialog>
      )}
    </div>
  );
}
