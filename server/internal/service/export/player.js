const $ = (id) => document.getElementById(id);
const video = $("film");
const story = EMBEDDED_STORY;
const media = EMBEDDED_MEDIA;
const config = EMBEDDED_CONFIG;
const labels = { money: "余钱", skill: "本事", kin: "牵挂", energy: "精力" };
let started = false;
let unlocked = false;
let resumeAfterDialog = false;
let chromeTimer;
let decisionTimer;

// ShowControls keeps subtitles clear during playback and restores controls on input.
function showControls() {
  clearTimeout(chromeTimer);
  $("cinema").classList.remove("watching");
  if (!video.paused && !unlocked) {
    chromeTimer = setTimeout(() => {
      if (!video.paused && !unlocked) $("cinema").classList.add("watching");
    }, 1700);
  }
}

// ChooseByNumber mirrors the visible choices without bypassing story conditions.
function chooseByNumber(event) {
  showControls();
  if (!unlocked || event.repeat || event.ctrlKey || event.altKey || event.metaKey || document.querySelector("dialog[open]")) return;
  const choice = story[state.node].choices?.[Number(event.key) - 1];
  if (choice) choose(choice, story[state.node]);
}

// Fresh returns the initial state for this exported story.
function fresh() {
  return { node: "start", stats: { money: 3, skill: 1, kin: 3, energy: 3 }, history: [], endings: [] };
}

let state = fresh();
try {
  const saved = JSON.parse(localStorage.getItem(config.storageKey));
  if (saved && story[saved.node] && saved.stats && Array.isArray(saved.history) && Array.isArray(saved.endings)) state = saved;
} catch {}

// Save persists the current route and discovered endings for this export only.
function save() {
  try { localStorage.setItem(config.storageKey, JSON.stringify(state)); } catch {}
}

// Allowed checks a choice against the current player stats.
function allowed(choice) {
  return Object.entries(choice.requires || {}).every(([key, value]) => (state.stats[key] || 0) >= value);
}

// Play starts the selected scene video when the browser permits autoplay.
function play() {
  if (!media.videos[state.node]) { reveal(); return; }
  video.play().catch(() => $("status").textContent = "点击播放继续，也可阅读本段文字。");
}

// Render loads the current scene into the reference cinema layout.
function render(auto = false) {
  const scene = story[state.node];
  unlocked = false;
  $("decision").hidden = true;
  $("cover").hidden = started;
  $("controls").hidden = !started;
  const heading = scene.ending ? "终场" : [scene.chapter, scene.title].filter(Boolean).join(" / ");
  clearTimeout(decisionTimer);
  const picked = state.history.at(-1);
  $("chapter").textContent = auto && picked ? "已选 · " + picked.text : heading;
  if (auto && picked) decisionTimer = setTimeout(() => { $("chapter").textContent = heading; }, 1550);
  $("status").textContent = "";
  video.pause();
  video.poster = media.images[scene.poster] || "";
  if (media.videos[state.node]) video.src = media.videos[state.node];
  else video.removeAttribute("src");
  video.load();
  $("progress").style.width = "0";
  $("clock").textContent = "00:00 / 00:00";
  $("skip").textContent = scene.ending ? "查看结局 →" : "直接做选择 →";
  if (auto) play();
}

// Reveal shows the reference choice overlay after the scene ends or is skipped.
function reveal() {
  if (!started) return;
  video.pause();
  unlocked = true;
  showControls();
  $("status").textContent = "";
  const scene = story[state.node];
  $("decision").hidden = false;
  $("decision-label").textContent = scene.ending
    ? "已抵达结局"
    : (scene.chapter || "剧情分支") + " / 轮到你决定";
  $("decision-title").textContent = scene.ending ? scene.title : "这一次，你怎么选？";
  $("choices").replaceChildren();
  $("ending").hidden = !scene.ending;
  for (const [index, choice] of (scene.choices || []).entries()) {
    const button = document.createElement("button");
    button.className = "choice";
    button.disabled = !allowed(choice);
    const number = document.createElement("span");
    number.className = "number";
    number.textContent = String(index + 1).padStart(2, "0");
    const body = document.createElement("span");
    const title = document.createElement("b");
    title.textContent = choice.text;
    const detail = document.createElement("small");
    detail.textContent = (choice.detail || "") + (allowed(choice) ? "" : " · 需要" + Object.entries(choice.requires || {}).map(([key, value]) => (labels[key] || key) + value).join("、"));
    body.append(title, detail);
    button.append(number, body);
    button.onclick = () => choose(choice, scene);
    $("choices").append(button);
  }
  if (scene.ending && !state.endings.includes(scene.ending)) {
    state.endings.push(scene.ending);
    save();
  }
}

// Choose applies a valid branch and records it in the life journal.
function choose(choice, scene) {
  if (!unlocked || !allowed(choice) || !story[choice.next]) return;
  unlocked = false;
  for (const [key, value] of Object.entries(choice.effect || {})) {
    state.stats[key] = Math.max(0, Math.min(7, (state.stats[key] || 0) + value));
  }
  state.history.push({ choiceId: choice.id, chapter: scene.chapter || "剧情", text: choice.memory || choice.text });
  state.node = choice.next;
  save();
  render(true);
}

// Begin starts the cinematic player from the cover.
function begin() {
  started = true;
  $("cover").hidden = true;
  $("controls").hidden = false;
  play();
}

// Modal pauses playback and opens a reference-style dialog.
function modal(id) {
  resumeAfterDialog = !video.paused;
  video.pause();
  $(id).showModal();
}

// Close dismisses a dialog and resumes an interrupted video.
function close(id) {
  $(id).close();
  if (resumeAfterDialog && !unlocked) play();
  resumeAfterDialog = false;
}

// Journal renders the route, stats, and ending collection.
function journal() {
  const notes = unlocked && story[state.node].ending ? config.afterword : null;
  $("journal").querySelector("h2").textContent = notes?.title || "我的人生手记";
  $("journal").querySelector(".eyebrow").textContent = notes?.intro || "每个选择，都留下了痕迹";
  $("stats").replaceChildren(...Object.entries(labels).map(([key, label]) => {
    const span = document.createElement("span");
    span.textContent = label + " " + (state.stats[key] || 0) + "/7";
    return span;
  }));
  $("memories").replaceChildren(...state.history.map((entry) => {
    const item = document.createElement("li");
    item.textContent = entry.chapter + " · " + entry.text;
    const note = notes?.choices?.[entry.choiceId];
    if (typeof note === "string" && note) {
      const line = document.createElement("div");
      line.style.color = "#e0bd83";
      line.textContent = note;
      item.append(line);
    }
    return item;
  }));
  if (!state.history.length) $("memories").textContent = "你的第一个选择，就在眼前。";
  $("collection").textContent = "已发现 " + state.endings.length + "/" + Object.keys(config.endingNames).length + "：" + state.endings.map((id) => config.endingNames[id] || id).join(" / ");
  modal("journal");
  if (notes?.source) $("collection").textContent += "　" + notes.source;
  $("journal").scrollTop = 0;
}

// Time formats a media timestamp as minutes and seconds.
function time(value) {
  return Number.isFinite(value) ? String(Math.floor(value / 60)).padStart(2, "0") + ":" + String(Math.floor(value % 60)).padStart(2, "0") : "00:00";
}

// ConfirmReset opens the restart dialog without discarding discovered endings.
function confirmReset() {
  if ($("journal").open) $("journal").close();
  modal("confirm");
}

document.title = config.title + " · 人生副本";
$("brand-title").textContent = config.title;
$("cover-heading").textContent = config.heading;
$("cover-eyebrow").textContent = config.eyebrow;
$("intro-text").textContent = config.intro;
$("ending-copy").textContent = config.endingCopy;
if (config.afterword) $("review").textContent = "揭晓原型 · 回看选择";
$("begin").disabled = false;
$("begin").textContent = state.node === "start" ? "开始故事  ▶" : "继续故事  ▶";
$("cinema").addEventListener("pointermove", showControls);
$("cinema").addEventListener("pointerdown", showControls);
document.addEventListener("keydown", chooseByNumber);

video.ontimeupdate = () => {
  $("clock").textContent = time(video.currentTime) + " / " + time(video.duration);
  $("progress").style.width = (video.duration ? video.currentTime / video.duration * 100 : 0) + "%";
};
video.onended = reveal;
video.onplay = () => { $("play").textContent = "Ⅱ 暂停"; showControls(); };
video.onpause = () => { $("play").textContent = "▶ 播放"; showControls(); };
video.onwaiting = () => { if (started && !unlocked) $("status").textContent = "正在载入画面…"; };
video.onplaying = () => $("status").textContent = "";
video.oncanplay = () => $("status").textContent = "";
video.onerror = () => $("status").textContent = "视频加载失败，可以阅读文字继续。";

$("begin").onclick = begin;
$("play").onclick = () => {
  if (!started) return begin();
  if (unlocked) { unlocked = false; $("decision").hidden = true; video.currentTime = 0; }
  if (video.paused) play(); else video.pause();
};
$("mute").onclick = () => { video.muted = !video.muted; $("mute").textContent = video.muted ? "声音关" : "声音开"; };
$("skip").onclick = reveal;
$("replay").onclick = () => { unlocked = false; $("decision").hidden = true; video.currentTime = 0; play(); };
$("full").onclick = async () => {
  try { if (document.fullscreenElement) await document.exitFullscreen(); else await $("cinema").requestFullscreen(); }
  catch { $("status").textContent = "当前浏览器不支持全屏，可横屏观看。"; }
};
$("menu").onclick = journal;
$("review").onclick = journal;
$("close-journal").onclick = () => close("journal");
$("text").onclick = () => {
  const scene = story[state.node];
  $("text-title").textContent = scene.title;
  const lines = config.transcripts?.[state.node] || scene.lines || [];
  $("lines").replaceChildren(...lines.map((line) => { const p = document.createElement("p"); p.textContent = line; return p; }));
  modal("transcript");
};
$("close-text").onclick = () => close("transcript");
$("text-choose").onclick = () => { resumeAfterDialog = false; $("transcript").close(); reveal(); };
for (const id of ["journal", "transcript", "confirm"]) $(id).addEventListener("cancel", () => { if (resumeAfterDialog && !unlocked) play(); resumeAfterDialog = false; });
$("restart").onclick = confirmReset;
$("again").onclick = confirmReset;
$("cancel").onclick = () => close("confirm");
$("reset").onclick = () => {
  $("confirm").close();
  const endings = state.endings;
  state = fresh();
  state.endings = endings;
  started = false;
  resumeAfterDialog = false;
  save();
  $("begin").textContent = "开始故事  ▶";
  render();
};
render();
