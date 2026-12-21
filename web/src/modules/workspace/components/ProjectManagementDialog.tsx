import { useRef, useState } from "react";
import { Download, Upload } from "lucide-react";
import { Button, Input } from "../../../components/ui";

import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "../../../components/ui/dialog";

import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { exportBundle, importBundle } from "../api/creative";
import { downloadProjectBundle } from "../utils/projectFiles";
import { getProject } from "../api/projects";
import { isDefinitiveManagementFailure, prepareManagementRequest, type PendingManagementRequest } from "../utils/managementRequest";
import type { Project } from "../types/project";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  project: Project;
  onBeforeAction: () => Promise<boolean>;
  savedSnapshot: () => Project | null;
  onAdopt: (project: Project) => void;
};

// ProjectManagementDialog imports and exports portable projects.
export function ProjectManagementDialog({ open, onOpenChange, project, onBeforeAction, savedSnapshot, onAdopt }: Props) {
  const [busy, setBusy] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const pendingImport = useRef<PendingManagementRequest<unknown> | null>(null);

  // DownloadBundle saves current edits before downloading the editable project package.
  async function downloadBundle() {
    if (busy) return;
    setBusy(true);
    try {
      if (!(await onBeforeAction())) return;
      const saved = savedSnapshot();
      if (!saved?.revisionId) throw new Error("请先创建并保存作品");
      const bundle = await exportBundle(saved.id);
      downloadProjectBundle(saved.title, bundle);
      if (Array.isArray(bundle.warnings) && bundle.warnings.length) message.warning(bundle.warnings.map(String).join("；"));
      message.success("工程文件已导出");
    } catch (error) { message.error(errorMessage(error)); }
    finally { setBusy(false); }
  }

  // UploadBundle imports the selected JSON as a separate project without replacing the original.
  async function uploadBundle(event: React.ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file || busy) return;
    setBusy(true);
    try {
      if (!(await onBeforeAction())) return;
      if (file.size > 192 * 1024 * 1024) throw new Error("工程文件超过 192 MB，无法导入");
      const content = await file.text();
      const bundle: unknown = JSON.parse(content);
      const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(content));
      const identity = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
      const action = prepareManagementRequest(pendingImport.current, identity, bundle);
      pendingImport.current = action;
      const imported = await importBundle(action.input, action.key);
      const latest = await getProject(imported.id);
      pendingImport.current = null;
      onAdopt(latest);
      onOpenChange(false);
      message.success("已导入为新作品");
    } catch (error) {
      if (isDefinitiveManagementFailure(error)) pendingImport.current = null;
      message.error(error instanceof SyntaxError ? "文件不是有效的 JSON 工程" : errorMessage(error));
    }
    finally { setBusy(false); }
  }

  return <Dialog open={open} onOpenChange={(value) => { if (!busy) onOpenChange(value); }}>
    <DialogContent className="max-h-[90dvh] w-[min(94vw,640px)] max-w-none overflow-y-auto bg-card p-6 text-foreground sm:max-w-none">
      <DialogHeader><DialogTitle>工程导入导出</DialogTitle><DialogDescription className="text-muted-foreground">导出或导入可编辑的工程文件。</DialogDescription></DialogHeader>
      <section className="space-y-3 rounded-xl bg-secondary p-4">
        <h3 className="text-sm font-semibold">工程导入与导出</h3>
        <p className="text-sm leading-6 text-muted-foreground">工程文件用于备份和继续编辑；导入会新建作品。用于游玩的 HTML 仍从顶部导出。</p>
        <div className="flex flex-wrap gap-2">
          <Button disabled={busy || !project.revisionId} onClick={() => void downloadBundle()}><Download size={14} />导出工程</Button>
          <Button disabled={busy} onClick={() => fileInput.current?.click()}><Upload size={14} />导入工程</Button>
        </div>
        <Input ref={fileInput} type="file" accept=".json,.forklane.json,application/json" className="sr-only" aria-label="导入 Forklane 工程文件" disabled={busy} onChange={(event) => void uploadBundle(event)} />
      </section>
    </DialogContent>
  </Dialog>;
}
