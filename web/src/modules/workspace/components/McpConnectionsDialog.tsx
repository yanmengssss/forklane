import { useEffect, useState } from "react";
import { Copy, KeyRound, Trash2 } from "lucide-react";
import { Button, Input, Textarea } from "../../../components/ui";
import { Label } from "../../../components/ui/label";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "../../../components/ui/dialog";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { createMcpCredential, listMcpCredentials, revokeMcpCredential } from "../api/mcp";
import type { McpCredential } from "../types/creative";

// McpConnectionsDialog manages revocable MCP connections and displays each new secret once.
export function McpConnectionsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const [items, setItems] = useState<McpCredential[]>([]);
  const [name, setName] = useState("我的 AI 客户端");
  const [issued, setIssued] = useState<{ id: string; token: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(false);
  const endpoint = `${window.location.origin}/mcp`;
  const configuration = `[mcp_servers.forklane]\nurl = "${endpoint}"\nbearer_token_env_var = "FORKLANE_MCP_TOKEN"`;

  useEffect(() => {
    if (!open) { setIssued(null); return; }
    let active = true;
    setLoading(true);
    void listMcpCredentials().then((value) => { if (active) setItems(value); })
      .catch((error) => { if (active) message.error(errorMessage(error)); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [open]);

  // CreateConnection issues a new named secret without persisting it in browser storage.
  async function createConnection(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!name.trim() || busy || loading) return;
    setBusy(true);
    try {
      const result = await createMcpCredential(name.trim());
      setItems((current) => [result.credential, ...current]);
      setIssued({ id: result.credential.id, token: result.token });
      message.success("连接凭据已创建，请在关闭窗口前复制");
    } catch (error) { message.error(errorMessage(error)); }
    finally { setBusy(false); }
  }

  // RevokeConnection immediately removes one credential's access.
  async function revokeConnection(id: string) {
    setBusy(true);
    try {
      await revokeMcpCredential(id);
      setItems((current) => current.filter((item) => item.id !== id));
      if (issued?.id === id) setIssued(null);
      message.success("连接凭据已撤销");
    } catch (error) { message.error(errorMessage(error)); }
    finally { setBusy(false); }
  }

  // CopyText copies the selected connection detail with accessible feedback.
  async function copyText(value: string) {
    try { await navigator.clipboard.writeText(value); message.success("已复制"); }
    catch { message.error("无法自动复制，请选中文字手动复制"); }
  }

  return <Dialog open={open} onOpenChange={(value) => { if (!busy) onOpenChange(value); }}>
    <DialogContent className="max-h-[90dvh] w-[min(94vw,680px)] max-w-none overflow-y-auto bg-card p-6 text-foreground sm:max-w-none">
      <DialogHeader>
        <DialogTitle>MCP 连接</DialogTitle>
        <DialogDescription className="text-muted-foreground">在 AI 客户端 添加 Forklane MCP，读取作品、提交创作内容与生成任务。</DialogDescription>
      </DialogHeader>
      <div className="space-y-5">
        <section className="space-y-2">
          <Label htmlFor="mcp-endpoint">服务地址</Label>
          <Input id="mcp-endpoint" value={endpoint} readOnly />
          <Button onClick={() => void copyText(endpoint)}><Copy size={14} />复制地址</Button>
        </section>
        <form onSubmit={(event) => void createConnection(event)} className="space-y-3 rounded-xl bg-secondary p-4">
          <Label htmlFor="mcp-connection-name">连接名称</Label>
          <Input id="mcp-connection-name" value={name} maxLength={80} onChange={(event) => setName(event.target.value)} />
          <Button type="submit" disabled={busy || loading || !name.trim()}><KeyRound size={14} />创建连接凭据</Button>
        </form>
        {issued && <section className="space-y-3 rounded-xl bg-secondary p-4">
          <Label htmlFor="mcp-new-secret">本次生成的凭据</Label>
          <Textarea id="mcp-new-secret" value={issued.token} readOnly rows={3} spellCheck={false} />
          <p className="text-xs leading-6 text-muted-foreground">只在本窗口显示。将它存入 AI 客户端 运行环境的 FORKLANE_MCP_TOKEN，不要放进聊天内容或项目文件。</p>
          <Button onClick={() => void copyText(issued.token)}><Copy size={14} />复制凭据</Button>
        </section>}
        <section className="space-y-2">
          <Label htmlFor="mcp-config">MCP 配置示例</Label>
          <Textarea id="mcp-config" value={configuration} readOnly rows={4} spellCheck={false} />
          <p className="text-xs leading-6 text-muted-foreground">配置环境变量后，添加此服务并重新连接；凭据所属账号决定可访问的作品。</p>
          <Button onClick={() => void copyText(configuration)}><Copy size={14} />复制配置</Button>
        </section>
        <section className="space-y-3" aria-label="已有连接">
          <h3 className="text-sm font-semibold">已有连接</h3>
          {!items.length && <p className="text-sm text-muted-foreground">还没有连接凭据。</p>}
          {items.map((item) => <div key={item.id} className="flex items-center justify-between gap-3 rounded-lg bg-secondary p-3">
            <div className="min-w-0"><p className="break-words text-sm">{item.name}</p><p className="text-xs text-muted-foreground">到期：{new Date(item.expiresAt).toLocaleString()}</p></div>
            <Button disabled={busy || loading} aria-label={`撤销 ${item.name}`} onClick={() => void revokeConnection(item.id)}><Trash2 size={14} />撤销</Button>
          </div>)}
        </section>
      </div>
    </DialogContent>
  </Dialog>;
}
