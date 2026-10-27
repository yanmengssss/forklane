import { Button, Dialog } from "../../../components/ui";

// RestoreMessageDialog confirms that the project and visible chat will return to a user's earlier message.
export function RestoreMessageDialog({ busy, onClose, onRestore }: {
  busy: boolean;
  onClose: () => void;
  onRestore: () => void;
}) {
  return (
    <Dialog title="回到这条消息之前" onClose={onClose} className="restore-dialog">
      <div className="restore-dialog-body">
        <p>作品剧情和画布位置将恢复到发送这条消息之前。</p>
        <p>这条及之后的对话会从当前列表移除，历史记录仍保留。</p>
        <div className="restore-dialog-actions">
          <Button type="button" onClick={onClose} disabled={busy}>取消</Button>
          <Button type="button" variant="primary" onClick={onRestore} disabled={busy}>
            {busy ? "正在恢复…" : "确认恢复"}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
