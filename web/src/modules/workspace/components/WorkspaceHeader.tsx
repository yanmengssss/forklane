import React from "react";
import { GitBranch, Check, Plus, Play, Save, LogOut, ListTodo, Download } from "lucide-react";
import { Button } from "../../../components/ui";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../../../components/ui/select";
import type { Project } from "../types/project";
import type { SessionUser } from "../../auth/api/session";
import type { useServerProjects } from "../utils/useServerProjects";

// WorkspaceHeader shows project switching and server save status.
export function WorkspaceHeader({
  project,
  server,
  onNew,
  onPlay,
  onExport,
  exporting,
  onOpenTaskCenter,
  isEmpty,
  user,
  onLogout,
}: {
  project: Project;
  server: ReturnType<typeof useServerProjects>;
  onNew: () => void;
  onPlay: () => void;
  onExport: () => void;
  exporting: boolean;
  onOpenTaskCenter: () => void;
  isEmpty: boolean;
  user: SessionUser;
  onLogout: () => void;
}) {
  return (
    <header className="app-header">
      <div className="brand">
        <span className="brand-mark">
          <GitBranch size={21} />
        </span>
        <b>Forklane</b>
      </div>
      <div className="header-actions">
        <span className="saved-state">
          <Check size={13} />
          {server.loading
            ? "加载中"
            : server.blocked
              ? "版本冲突"
              : server.failed
                ? "保存失败"
                : server.busy || server.dirty
                  ? "保存中"
                  : "已保存"}
        </span>
        {server.failed && (
          <Button
            aria-label="重试保存"
            disabled={server.busy || server.blocked}
            onClick={server.save}
          >
            <Save size={15} />
          </Button>
        )}
        {server.blocked && (
          <Button
            aria-label="保存为新作品"
            title="将当前编辑保存为新作品"
            disabled={server.busy}
            onClick={server.recoverConflict}
          >
            <Save size={15} />
            <span>保存为新作品</span>
          </Button>
        )}
        <Select
          value={project.revisionId ? project.id : undefined}
          disabled={server.busy}
          onOpenChange={(open) => {
            if (open) server.refresh();
          }}
          onValueChange={server.open}
        >
          <SelectTrigger
            className="server-project-select border-0 bg-[#111b36] text-[13px]! text-[var(--ink)]"
            aria-label="选择服务端作品"
            title={project.title}
          >
            <SelectValue placeholder="选择作品" />
          </SelectTrigger>
          <SelectContent
            position="popper"
            className="border border-[#7381bc4a] bg-[#17213d] text-[#f4f2ff]"
          >
            {project.revisionId &&
              !server.items.some((item) => item.id === project.id) && (
                <SelectItem className="text-xs" value={project.id}>
                  {project.title}
                </SelectItem>
              )}
            {server.items.map((item) => (
              <SelectItem className="text-xs" key={item.id} value={item.id}>
                {item.title}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button aria-label="新建作品" disabled={server.busy} onClick={onNew}>
          <Plus size={15} />
          <span>新建作品</span>
        </Button>
        <Button
          aria-label="任务中心"
          disabled={isEmpty}
          onClick={onOpenTaskCenter}
        >
          <ListTodo size={15} />
          <span>任务中心</span>
        </Button>
        <Button variant="primary" disabled={isEmpty} onClick={onPlay}>
          <Play size={15} />
          试玩
        </Button>
        <Button aria-label="导出 HTML" disabled={isEmpty || exporting || server.blocked} onClick={onExport}>
          <Download size={15} />
          <span>{exporting ? "导出中" : "导出 HTML"}</span>
        </Button>
        <Button
          aria-label="退出登录"
          title={user?.name || user?.email || "退出登录"}
          disabled={server.busy || server.loading}
          onClick={onLogout}
        >
          <LogOut size={15} />
        </Button>
      </div>
    </header>
  );
}
