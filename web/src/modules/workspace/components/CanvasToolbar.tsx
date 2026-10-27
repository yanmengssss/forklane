import React from "react";
import { Plus, Undo2, Redo2, Maximize, LayoutGrid } from "lucide-react";
import { Button } from "../../../components/ui";

// CanvasToolbar exposes graph actions as accessible floating controls.
export function CanvasToolbar({
  onAdd,
  onUndo,
  onRedo,
  canUndo,
  canRedo,
  onFit,
  onLayout,
}: {
  onAdd: () => void;
  onUndo: () => void;
  onRedo: () => void;
  canUndo: boolean;
  canRedo: boolean;
  onFit: () => void;
  onLayout: () => void;
}) {
  return (
    <div className="canvas-toolbar" aria-label="画布工具栏">
      <Button
        variant="ghost"
        title="添加剧情"
        aria-label="添加剧情"
        onClick={onAdd}
      >
        <Plus size={19} />
      </Button>
      <span className="toolbar-divider" />
      <Button
        variant="ghost"
        title="撤销"
        aria-label="撤销"
        disabled={!canUndo}
        onClick={onUndo}
      >
        <Undo2 size={18} />
      </Button>
      <Button
        variant="ghost"
        title="重做"
        aria-label="重做"
        disabled={!canRedo}
        onClick={onRedo}
      >
        <Redo2 size={18} />
      </Button>
      <span className="toolbar-divider" />
      <Button
        variant="ghost"
        title="适应画布"
        aria-label="适应画布"
        onClick={onFit}
      >
        <Maximize size={18} />
      </Button>
      <Button
        variant="ghost"
        title="自动排版"
        aria-label="自动排版"
        onClick={onLayout}
      >
        <LayoutGrid size={18} />
      </Button>
    </div>
  );
}
