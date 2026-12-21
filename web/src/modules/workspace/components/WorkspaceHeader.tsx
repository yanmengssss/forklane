import React from "react";
import {
  CheckCheck,
  CloudOff,
  LoaderCircle,
  Plus,
  Play,
  Save,
  LogOut,
  ListTodo,
  Download,
} from "lucide-react";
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
        <span aria-hidden="true" className="brand-mark" />
        <b>Forklane</b>
        <span className="brand-divider" />
        <Select
          value={project.revisionId ? project.id : undefined}
          disabled={server.busy}
          onOpenChange={(open) => {
            if (open) server.refresh();
          }}
          onValueChange={server.open}
        >
          <SelectTrigger
            className="server-project-select border-0"
            aria-label="选择服务端作品"
            title={project.title}
          >
            <SelectValue placeholder="选择作品" />
          </SelectTrigger>
          <SelectContent position="popper" className="project-list">
            {project.revisionId && !server.items.some((item) => item.id === project.id) && (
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
        {(!isEmpty || server.loading || server.failed || server.blocked) && (
          <span className="saved-state" role="status">
            {server.failed || server.blocked ? (
              <CloudOff />
            ) : server.loading || server.dirty || server.busy ? (
              <LoaderCircle className="animate-spin" />
            ) : (
              <CheckCheck />
            )}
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
        )}
        {server.failed && (
          <Button
            variant="ghost"
            aria-label="重试保存"
            disabled={server.busy || server.blocked}
            onClick={server.save}
          >
            <Save size={15} />
          </Button>
        )}
        {server.blocked && (
          <Button
            variant="ghost"
            aria-label="保存为新作品"
            title="将当前编辑保存为新作品"
            disabled={server.busy}
            onClick={server.recoverConflict}
          >
            <Save size={15} />
            <span>保存为新作品</span>
          </Button>
        )}
      </div>
      <div className="header-actions">
        <Button variant="ghost" aria-label="新建作品" disabled={server.busy} onClick={onNew}>
          <Plus size={15} />
          <span>新建作品</span>
        </Button>
        <Button variant="ghost" aria-label="任务中心" disabled={isEmpty} onClick={onOpenTaskCenter}>
          <ListTodo size={15} />
          <span>任务中心</span>
        </Button>
        <Button
          aria-label="导出 HTML"
          disabled={isEmpty || exporting || server.blocked}
          onClick={onExport}
        >
          <Download size={15} />
          <span>{exporting ? "导出中" : "导出 HTML"}</span>
        </Button>
        <Button variant="primary" aria-label="试玩" disabled={isEmpty} onClick={onPlay}>
          <Play size={15} fill="currentColor" />
          <span>试玩</span>
        </Button>
        <Button
          variant="ghost"
          aria-label="退出登录"
          title={user.name || user.email || "退出登录"}
          disabled={server.busy || server.loading}
          onClick={onLogout}
        >
          <LogOut size={15} />
        </Button>
      </div>
    </header>
  );
}
