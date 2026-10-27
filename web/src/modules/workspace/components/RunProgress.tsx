import { useEffect, useState } from "react";
import { Check, Clock3, LoaderCircle, Square, X } from "lucide-react";
import { JOB_STATUS } from "../enum/jobs";
import type { RunProgress as Progress } from "../types/api";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "../../../components/ui/accordion";

// FormatDuration shows short elapsed times in seconds and longer runs in minutes.
function formatDuration(milliseconds: number) {
  const seconds = Math.max(0, Math.floor(milliseconds / 1000));
  if (seconds < 60) return `${seconds}s`;
  return `${Math.floor(seconds / 60)}m ${seconds % 60}s`;
}

// RunProgress presents one compact live process row with its verified steps available on demand.
export function RunProgress({ progress }: { progress: Progress }) {
  const [now, setNow] = useState(Date.now());
  const active =
    progress.status === JOB_STATUS.RUNNING ||
    progress.status === JOB_STATUS.QUEUED ||
    progress.status === JOB_STATUS.DISPATCHING;
  useEffect(() => {
    if (!active) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [active]);
  const failed = progress.status === JOB_STATUS.FAILED;
  const cancelled = progress.status === JOB_STATUS.CANCELLED;
  const latest = progress.items.at(-1)?.label || "正在处理请求";
  const startedAt = Date.parse(
    progress.startedAt || progress.items[0]?.at || "",
  );
  const endedAt = active
    ? now
    : Date.parse(progress.endedAt || progress.items.at(-1)?.at || "");
  const duration =
    Number.isFinite(startedAt) && Number.isFinite(endedAt)
      ? formatDuration(endedAt - startedAt)
      : null;
  const summary = active
    ? latest
    : failed
      ? `执行失败 · ${progress.failure || "请重试"}`
      : cancelled
        ? "已停止"
        : `执行过程 · ${progress.items.length} 步`;

  return (
    <Accordion type="single" collapsible>
      <AccordionItem value="steps" className="run-progress">
        <AccordionTrigger className="run-progress-trigger" aria-label={summary}>
          <span className="run-progress-icon" aria-hidden="true">
            {active ? (
              <LoaderCircle size={14} className="run-progress-spin" />
            ) : failed ? (
              <X size={14} />
            ) : cancelled ? (
              <Square size={11} fill="currentColor" />
            ) : (
              <Check size={14} />
            )}
          </span>
          <span className="run-progress-summary" role="status">
            {summary}
          </span>
          {duration && (
            <span className="run-progress-duration">
              <Clock3 size={12} aria-hidden="true" />
              {duration}
            </span>
          )}
        </AccordionTrigger>
        <AccordionContent>
          <ol>
            {progress.items.map((step) => (
              <li key={step.sequence}>
                <span>{step.label}</span>
                <time dateTime={step.at}>
                  {new Date(step.at).toLocaleTimeString("zh-CN", {
                    hour12: false,
                  })}
                </time>
              </li>
            ))}
          </ol>
        </AccordionContent>
      </AccordionItem>
    </Accordion>
  );
}
