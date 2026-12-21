import React, { useEffect, useRef, useState } from "react";
import { RotateCcw, ArrowRight, Flag } from "lucide-react";
import { Button, Dialog } from "../../../components/ui";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "../../../components/ui/accordion";
import { message } from "../../../components/message";
import { useImageUrl } from "../utils/useImageUrl";
import type { Choice, Story } from "../types/project";
import type { NodeMedia } from "../utils/projectMedia";

const INITIAL_STATS: Record<string, number> = {
  money: 3,
  skill: 1,
  kin: 3,
  energy: 3,
};
const STAT_LABELS: Record<string, string> = {
  money: "余钱",
  skill: "本事",
  kin: "牵挂",
  energy: "精力",
};

// PlaytestDialog runs the current editable story with local choice state.
export function PlaytestDialog({
  story,
  startId,
  onClose,
  mediaByNode,
}: {
  story: Story;
  startId: string;
  onClose: () => void;
  mediaByNode: Record<string, NodeMedia>;
}) {
  const screen = useRef<HTMLDivElement>(null);
  const [id, setId] = useState(startId);
  const [run, setRun] = useState(0);
  const [stats, setStats] = useState(INITIAL_STATS);
  const scene = story[id];
  const [videoEnded, setVideoEnded] = useState(false);
  const [playbackTime, setPlaybackTime] = useState(0);
  const uploadedPosterUrl = useImageUrl(scene.poster);
  const posterUrl = uploadedPosterUrl || mediaByNode[id]?.posterUrl;
  const videoUrl = mediaByNode[id]?.videoUrl;
  const videoFrames = mediaByNode[id]?.videoFrames || [];
  let elapsed = 0;
  const activeFrame = videoFrames.find((frame) => {
    elapsed += frame.durationSeconds;
    return playbackTime < elapsed;
  });
  useEffect(() => {
    screen.current?.closest(".playtest-dialog")?.scrollTo({ top: 0 });
    setVideoEnded(false);
    setPlaybackTime(0);
  }, [id, run]);
  // CanChoose validates the option against this test run's current state.
  function canChoose(choice: Choice) {
    return Object.entries(choice.requires || {}).every(([key, value]) => stats[key] >= value);
  }
  // Choose applies an option's effects and plays the next connected scene.
  function choose(choice: Choice) {
    if (!story[choice.next]) return message.warning("这个选项尚未连接到剧情片段");
    const nextStats = { ...stats };
    Object.entries(choice.effect || {}).forEach(([key, value]) => {
      nextStats[key] = Math.max(0, Math.min(7, (nextStats[key] || 0) + value));
    });
    setStats(nextStats);
    setId(choice.next);
  }
  // ReplayScene reloads just the current clip and preserves all choices and stats.
  function replayScene() {
    setRun((previous) => previous + 1);
  }
  // Restart resets the test run to its selected starting scene.
  function restart() {
    replayScene();
    setId(startId);
    setStats(INITIAL_STATS);
  }
  const transcript = (
    <div key={id} className="text-scene">
      {(scene.lines || []).map((line, index) => (
        <p key={index}>{line}</p>
      ))}
    </div>
  );
  return (
    <Dialog title="作品试玩" onClose={onClose} className="playtest-dialog">
      <div className="playtest-layout">
        <div className="playtest-screen" ref={screen}>
          {videoUrl ? (
            <div className="playtest-media">
              <video
                key={id + "-" + run}
                src={videoUrl}
                poster={posterUrl}
                controls={!videoEnded || !posterUrl}
                onPlay={() => setVideoEnded(false)}
                autoPlay
                playsInline
                onTimeUpdate={(event) => setPlaybackTime(event.currentTarget.currentTime)}
                onEnded={() => setVideoEnded(true)}
                aria-label={`${scene.title}的视频`}
                className="playtest-image"
              />
              {videoEnded && posterUrl && (
                <div className="scene-replay">
                  <img className="playtest-image" src={posterUrl} alt="" />
                  <Button onClick={replayScene}>
                    <RotateCcw size={16} />重看本段
                  </Button>
                </div>
              )}
              {!videoEnded && !mediaByNode[id]?.captionsBurned && !!activeFrame?.subtitle && (
                <p className="pointer-events-none absolute bottom-14 left-1/2 z-10 w-[90%] -translate-x-1/2 rounded bg-black/75 px-3 py-2 text-center text-base text-white">
                  {activeFrame.subtitle}
                </p>
              )}
            </div>
          ) : (
            posterUrl && (
              <div className="playtest-media">
                <img className="playtest-image" src={posterUrl} alt="" />
              </div>
            )
          )}
          {videoUrl || posterUrl
            ? !!scene.lines?.length && (
                <Accordion key={id} type="single" collapsible>
                  <AccordionItem value="transcript">
                    <AccordionTrigger>本段文字</AccordionTrigger>
                    <AccordionContent>{transcript}</AccordionContent>
                  </AccordionItem>
                </Accordion>
              )
            : transcript}
        </div>
        <div className="playtest-sidebar">
          <span className="eyebrow">{scene.chapter}</span>
          <h2>{scene.title}</h2>
          <dl className="stat-list">
            {Object.entries(stats).map(([key, value]) => (
              <div key={key}>
                <dt>{STAT_LABELS[key]}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
          {startId !== "start" && (
            <small className="domain-note">中途测试使用初始数值，不代表完整前置路线。</small>
          )}
          <div className="playtest-choices">
            {videoUrl && !videoEnded ? (
              <p role="status">{scene.ending ? "片尾将揭晓结局" : "本段播放结束后可做出选择"}</p>
            ) : scene.ending ? (
              <div className="ending-result">
                <Flag size={24} />
                <h3>已抵达结局</h3>
                <p>{scene.title}</p>
              </div>
            ) : (
              (scene.choices || []).map((choice, index) => (
                <Button key={index} disabled={!canChoose(choice)} onClick={() => choose(choice)}>
                  <span>
                    <b>{choice.text}</b>
                    {(choice.detail || !canChoose(choice)) && (
                      <small>
                        {choice.detail}
                        {choice.detail && !canChoose(choice) ? " · " : ""}
                        {!canChoose(choice) ? "条件未满足" : ""}
                      </small>
                    )}
                  </span>
                  <ArrowRight size={16} />
                </Button>
              ))
            )}
          </div>
          <Button variant="ghost" onClick={restart}>
            <RotateCcw size={14} />
            重新试玩
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
