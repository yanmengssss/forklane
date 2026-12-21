import { useEffect, useRef, useState } from "react";
import { message } from "../../../../components/message";
import { errorMessage } from "../../../../utils/request";
import { readTimeline, writeTimeline } from "../../api/audioPreview";
import type { TimelineState, Scope } from "../../types/timeline";
import { checkTimeline } from "../../utils/videoTimeline";

type History = { before: TimelineState[]; now: TimelineState; after: TimelineState[] };

// UseEditSession initializes once per mounted node and serializes saves independently of background polling.
export function useEditSession(scope: Scope, initial: TimelineState) {
  const key = "forklane:edit:v2:" + JSON.stringify([scope.projectId, scope.revisionId, scope.nodeId]);
  const [history, setHistory] = useState<History>({ before: [], now: initial, after: [] });
  const [ready, setReady] = useState(false);
  const [status, setStatus] = useState("读取工程中");
  const [saved, setSaved] = useState(false);
  const version = useRef(-1);
  const pending = useRef<Promise<boolean>>(Promise.resolve(true));
  const last = useRef(initial);
  const current = useRef(initial);
  const [preview, setPreview] = useState<TimelineState>();
  const stable = useRef({ scope, initial, key }).current;

  useEffect(() => {
    let active = true;
    // Restore protects newer server data from stale local fallbacks.
    async function restore() {
      let state = stable.initial;
      try {
        const result = await readTimeline(stable.scope);
        if (!active) return;
        version.current = result.version;
        if (result.version) {
          state = {
            frames: result.frames,
            audio: {
              ...result.audio,
              edit: { tracks: result.audio.edit.tracks || [] },
              narratorVoice: result.audio.narratorVoice || "yunxi",
              characterVoices: result.audio.characterVoices || {},
            },
          };
          setSaved(true);
        }
        setStatus(result.version ? "已保存" : "新草稿");
      } catch {
        if (!active) return;
        setStatus("仅本机");
        message.warning("暂时无法读取服务端工程，修改会留在本机");
      }
      last.current = state;
      try {
        const local = JSON.parse(localStorage.getItem(stable.key) || "null");
        if (
          local?.state?.frames?.length &&
          (local.version === version.current || version.current < 0 || (local.version < 0 && version.current === 0))
        ) {
          state = local.state;
          if (version.current < 0) version.current = local.version;
          setStatus("本机草稿");
        } else if (local?.state?.frames?.length) {
          message.warning("服务端已有其他版本，本机未同步的副本未自动覆盖服务端");
        }
      } catch {
        /* Ignore invalid local cache. */
      }
      current.current = state;
      setHistory({ before: [], now: state, after: [] });
      setReady(true);
    }
    void restore();
    return () => {
      active = false;
    };
  }, [stable]);

  // Save coalesces pending writes and uses the newest confirmed version at dispatch.
  function save(force = false) {
    const request = pending.current.then(async () => {
      const state = current.current;
      if (state === last.current && (!force || version.current > 0)) return true;
      if (checkTimeline(state)) {
        setStatus("仅本机 · 待调整");
        return false;
      }
      setStatus("保存中");
      try {
        if (version.current < 0) {
          const existing = await readTimeline(stable.scope);
          if (existing.version) throw new Error("服务端已有工程，请重新打开核对，已保留本机副本");
          version.current = 0;
          backup(current.current);
        }
        const result = await writeTimeline(stable.scope, state, version.current);
        version.current = result.version;
        last.current = state;
        setSaved(true);
        if (current.current === state) {
          setStatus("已保存");
          try {
            if (localStorage.getItem(key) === JSON.stringify({ version: result.version - 1, state }))
              localStorage.removeItem(key);
          } catch {
            /* Optional backup. */
          }
        } else {
          backup(current.current);
        }
        return true;
      } catch (err) {
        setStatus("仅本机 · 同步失败");
        message.error(errorMessage(err));
        return false;
      }
    });
    pending.current = request;
    return request;
  }

  // Backup retains recovery data while the network request is pending.
  function backup(state: TimelineState) {
    try {
      localStorage.setItem(key, JSON.stringify({ version: version.current, state }));
    } catch {
      message.warning("本机空间不足，请保存后再离开");
    }
  }

  // Apply records one undo step per committed operation, including a complete pointer gesture.
  function apply(state: TimelineState) {
    setPreview(undefined);
    if (!ready || state === current.current) return;
    current.current = state;
    backup(state);
    setStatus("待保存");
    setHistory((h) => ({ before: [...h.before.slice(-59), h.now], now: state, after: [] }));
  }

  // Travel moves through history without overwriting the redo branch.
  function travel(undo: boolean) {
    const { before, now, after } = history;
    const state = undo ? before.at(-1) : after[0];
    if (!state) return;
    current.current = state;
    backup(state);
    setHistory(
      undo
        ? { before: before.slice(0, -1), now: state, after: [now, ...after] }
        : { before: [...before, now], now: state, after: after.slice(1) },
    );
    setStatus("待保存");
    if (state === last.current) {
      try {
        localStorage.removeItem(key);
      } catch {
        /* No local cache. */
      }
      setStatus("已还原");
    }
  }

  useEffect(() => {
    if (!ready || history.now === last.current) return;
    const timer = setTimeout(save, 700);
    return () => clearTimeout(timer);
  }, [history.now, ready]);
  return {
    ready,
    status,
    saved,
    apply,
    preview: setPreview,
    save,
    travel,
    state: preview || history.now,
    committed: history.now,
    canUndo: !!history.before.length,
    canRedo: !!history.after.length,
  };
}
