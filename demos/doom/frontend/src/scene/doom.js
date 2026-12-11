// Iron and Emerald: action API, timeline player, HUD. Ported from the approved look-dev
// (doom-lookdev/directions/iron-emerald/main.js at 094ed36); the look, the budgets, the
// warm-up, adaptive resolution, #stats and the test panel are that file's. Added for the
// real demo: the live mode (Enter starts a call, captions come from the call, the
// visitor's gestures leave as typed events), the screens in screens.js, the verdict and
// unmask scenes, dismiss back to the attract loop, and the session log.
import { gsap } from "gsap";
import { TIMELINE, BEATS, CHAPTERS, MAP_MARKERS, QUESTIONS } from "./timeline.js";
import { createWorld } from "./world.js";
import { createAudio } from "./audio.js";
import { sigilSVG } from "./sigil.js";
import { createScreens } from "./screens.js";
import { emit as busEmit } from "../bus.ts";
import { sessionLog } from "../sessionLog.ts";
import { crowd } from "../crowd.ts";

// mode "preview": the look-dev show (Enter plays the scripted timeline, no call).
// mode "live": Enter starts a call; the brain's actions drive the scene.
export async function bootDoom({ mode = "live", canEnter = () => true } = {}) {
const LIVE = mode === "live";
const Q = new URLSearchParams(location.search);
const MUTE = Q.get("mute") === "1";
// quality: ?quality=<tier> (local) or #quality=<tier> (the hosted artifact strips query strings),
// else a choice made in the test panel (sessionStorage), else auto: the device profile picks the
// tier (world.js / gpu.js), with the runtime switch to low on top.
// ?msaa=<n> and ?selftest=0 are diagnostics for the profile (see createWorld).
const ssGet = (k) => { try { return sessionStorage.getItem(k); } catch { return null; } };
const ssSet = (k, v) => { try { v == null ? sessionStorage.removeItem(k) : sessionStorage.setItem(k, v); } catch {} };
const HASH = new URLSearchParams(location.hash.replace(/^#/, ""));
const TIER_NAMES = ["ultra", "high", "medium", "low", "minimal"];
const Q_FORCED = [Q.get("quality"), HASH.get("quality"), ssGet("doom.quality")].find(q => TIER_NAMES.includes(q)) || null;
const QUALITY = Q_FORCED || "auto";
const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => [...r.querySelectorAll(s)];
const ROMAN = ["I", "II", "III", "IV", "V", "VI"];
gsap.ticker.lagSmoothing(0);

const audio = createAudio(MUTE);
const hud = $("#hud");

// ------------------------------------------------------------------ HUD scale (design units)
let S = 1, HUD_W = 1920, HUD_H = 1080;
function fitHud() {
  const w = window.innerWidth, h = window.innerHeight;
  // 16:9 designs on a 1920x1080 canvas; 4:3 (iPad) on a 1600-wide canvas so type stays large
  const designW = w / h < 1.6 ? 1600 : 1920;
  S = Math.min(w / designW, h / 1080);
  hud.classList.toggle("narrow", w / S < 1800);
  HUD_W = w / S; HUD_H = h / S;
  hud.style.width = `${HUD_W}px`;
  hud.style.height = `${HUD_H}px`;
  hud.style.transform = `scale(${S})`;
  document.documentElement.style.setProperty("--s", String(S));   // the gate uses the same scale
}
fitHud();
window.addEventListener("resize", () => { fitHud(); markLayoutDirty(2); });

// static pieces
$("#seal .mark").innerHTML = sigilSVG({ stroke: "currentColor", knockColor: "#171c20" });
$("#gate-sigil").innerHTML = sigilSVG({ stroke: "currentColor", knockColor: "#020403" });
$("#host-sigil .mark").innerHTML = sigilSVG({ stroke: "currentColor", knockColor: "#020403" });
$("#chapter-rail").innerHTML = `<div class="fill"></div>` + CHAPTERS.map((c, i) => `<div class="n" data-id="${c.id}"><b></b><span>${ROMAN[i]}</span></div>`).join("");
// gate title: each letter carves in after the sigil has drawn
{
  const h = $("#gate-title"), text = h.textContent.trim();
  h.setAttribute("aria-label", text);
  let k = 0;
  h.innerHTML = text.split(" ").map(w => `<span style="white-space:nowrap">${[...w].map(ch => `<span class="gl" aria-hidden="true" style="animation-delay:${(1.5 + 0.05 * k++).toFixed(2)}s">${ch}</span>`).join("")}</span>`).join(" ");
}
for (const m of MAP_MARKERS) { const el = $(`.mk-label[data-id="${m.id}"] .name`); if (el) el.textContent = m.label; }

const initial = () => ({ scene: null, chapter: null, focus: null, map: "off", mood: { anger: 0, amusement: 0, respect: 0 }, question: null, verdict: null, doombot_step: 0, caption: null, address_as: null, q_number: 0, q_total: 0, crown: null, suggestions: [] });
let ST = initial();
const PC = { mic_muted: false, captions_on: false };   // player controls survive seek()

// ------------------------------------------------------------------ API first (the page's load event must find it)
let world = null;
let live = false;   // the world is built, warmed (every shader compiled) and has drawn a frame
let readyResolve;
const ready = new Promise(r => (readyResolve = r));
const pending = [];
const whenWorld = (fn) => (...args) => { if (live) return fn(...args); pending.push(() => fn(...args)); };
window.doom = {
  ready,
  dispatch: (a, o) => { try { return whenWorld(dispatch)(a, o); } catch (e) { console.warn("[doom]", e); } },
  state: () => JSON.parse(JSON.stringify({ ...ST, ...PC })),
  play: () => whenWorld(play)(),
  seek: (id) => whenWorld(seek)(id),
  beats: BEATS,
  mode,
  // the call's half (Call.tsx): captions from the voice, Doom's speaking state, the call ending
  live: {
    botText: (text) => whenWorld(liveBotText)(String(text ?? "")),
    userText: (text, final) => whenWorld(liveUserText)(String(text ?? ""), !!final),
    speaking: (on) => whenWorld(liveSpeaking)(!!on),
    userStarted: () => whenWorld(liveUserStarted)(),
    failed: (message) => whenWorld(callFailed)(String(message ?? "")),
    connected: () => whenWorld(callConnected)(),
    get micMuted() { return PC.mic_muted; },
  },
  log: () => sessionLog.entries(),
};

// ------------------------------------------------------------------ enter gate: warm-up progress
// The forged line on the gate tracks real milestones: world built (0.3), every shader compiled
// by world.warmup() (0.3 -> 0.95, from its progress callback when it reports one, otherwise an
// easing creep that never reaches the milestone on its own), first frame drawn (1). Enter stays
// disabled until then, so the show never starts on a cold GPU.
const gateEl = $("#gate"), gateFill = $("#gate-fill"), enterBtn = $("#enter");
const prog = { base: 0.03, span: 0.27, t0: performance.now(), tau: 1200, ext: null, shown: 0, timer: 0 };
function progStage(base, span, tau) { prog.base = Math.max(prog.shown, base); prog.span = Math.max(0, base + span - prog.base); prog.t0 = performance.now(); prog.tau = tau; prog.ext = null; drawProg(); }
function drawProg() {
  const f = prog.ext != null ? prog.ext : 0.9 * (1 - Math.exp(-(performance.now() - prog.t0) / prog.tau));
  const v = Math.min(1, Math.max(prog.shown, prog.base + prog.span * Math.min(1, f)));
  if (v - prog.shown < 0.002 && v < 1) return;
  prog.shown = v;
  if (gateFill) gateFill.style.transform = `scaleX(${v.toFixed(3)})`;
}
prog.timer = setInterval(drawProg, 100);
function gateWarm() {
  clearInterval(prog.timer); prog.ext = 1; prog.base = 1; prog.span = 0; drawProg();
  gateEl.classList.add("warm");
  enterBtn.disabled = false; enterBtn.removeAttribute("aria-disabled");
}

// ------------------------------------------------------------------ world
world = await createWorld($("#gl"), {
  quality: QUALITY, chapters: CHAPTERS,
  msaa: Q.has("msaa") ? Number(Q.get("msaa")) : null, selfTest: Q.get("selftest") !== "0", frameCheck: Q.get("framecheck") !== "0",
  fx: {
    thunder: (i, d) => audio.thunder(i, d),
    build: (l) => audio.build(l),
    lock: () => audio.clank(0.5, 1.3),
    shatter: () => audio.shatter(),
    step: (l) => audio.step(l),
  },
});

progStage(0.3, 0.65, 2500);
if (Q.get("debug") === "1") window.__world = world;

// A lost WebGL context: a small notice instead of a silent black hall. The world skips frames
// until the browser restores it (three.js rebuilds its GL state, the hall draws again). If it
// is not back within a few seconds, the page reloads when no call is running; during a call
// the call goes on, and the page reloads once it has ended.
if (typeof world.onContext === "function") {
  const notice = document.createElement("div");
  notice.id = "gpu-notice"; notice.setAttribute("role", "status");
  notice.textContent = "The hall flickers\u2026 restoring";
  document.body.appendChild(notice);
  let lostTimer = null;
  world.onContext((lost) => {
    notice.classList.toggle("on", lost);
    clearInterval(lostTimer); lostTimer = null;
    if (!lost) return;
    const t0 = performance.now();
    lostTimer = setInterval(() => {
      if (!world.contextLost) { clearInterval(lostTimer); lostTimer = null; return; }
      let inCall = false;
      try { inCall = LIVE && sessionOn; } catch {}
      if (performance.now() - t0 < 6000 || inCall) return;
      console.warn("[doom/gpu] context not restored; reloading the page (no call running)");
      clearInterval(lostTimer); location.reload();
    }, 1000);
  });
}
// ------------------------------------------------------------------ state
const cap = { text: "", speaker: null, start: 0, end: 0, shown: 0, done: 0, words: [], at: [] };
let rail = { seen: new Set(), on: null };
let localSummons = false;

// The Unmasking stops the room: the loop stops drawing, so the canvas holds its last frame,
// which then drains of colour and peels away (style.css: body.frozen / .peeled).
let frozen = false;
function freeze(on, inst) {
  frozen = !!on;
  const gl = $("#gl");
  gsap.killTweensOf(gl);
  document.body.classList.toggle("frozen", frozen);
  if (!frozen || inst) { gl.style.clipPath = ""; gsap.set(gl, { filter: frozen ? "grayscale(1) brightness(.3)" : "none" }); document.body.classList.toggle("peeled", frozen); return; }
  audio.duck(true);
  const peel = { p: 0 };
  gsap.timeline()
    .to(gl, { filter: "grayscale(1) brightness(.55) contrast(1.15)", duration: 0.9, ease: "power2.out" }, 0)
    .add(() => { audio.glitch(0.5); document.body.classList.add("peeled"); }, 0.9)
    .to(peel, { p: 1, duration: 1.8, ease: "power3.inOut", onUpdate: () => {
      // a slanted edge sweeps right to left, leaving the bare grid behind
      const x = 100 - peel.p * 140;
      gl.style.clipPath = `polygon(0 0, ${Math.max(0, x + 30)}% 0, ${Math.max(0, x)}% 100%, 0 100%)`;
    } }, 0.9)
    .to(gl, { filter: "grayscale(1) brightness(.3)", duration: 1.2 }, 0.9);
}

const emitEvent = (ev) => {
  sessionLog.event(ev.event, ev.payload || {});
  if (LIVE) busEmit("app-event", ev);
  else console.info("[doom] event (preview, not sent)", ev.event, ev.payload);
};
const screens = createScreens({ hud, audio, plateIn, plateOut, flashSeam, emit: emitEvent, freeze, pauseCountdown: (on) => { try { world.pauseCountdown?.(on); } catch {} } });
screens.bindHost(() => hostReset());

// Every plate arrives with weight: a slide that overshoots its mark, locks with a strike and a
// seam flash, then settles. Leaves with a short, clean pull-back.
function flashSeam(el) { const sm = $(".seam", el); if (sm) { sm.classList.remove("flash"); void sm.offsetWidth; sm.classList.add("flash"); } }
function plateIn(el, inst, { from = { x: 64 }, delay = 0, pitch = 1 } = {}) {
  gsap.killTweensOf(el);
  if (inst) { gsap.set(el, { x: 0, y: 0, opacity: 1 }); return; }
  const tl = gsap.timeline({ delay });
  tl.fromTo(el, { ...from, opacity: 0 }, { x: 0, y: 0, opacity: 1, duration: 0.72, ease: "back.out(1.7)" }, 0);
  tl.add(() => { audio.lock(pitch); flashSeam(el); }, 0.3);
}
function plateOut(el, inst, to = { x: 32 }) {
  gsap.killTweensOf(el);
  if (inst) { gsap.set(el, { opacity: 0 }); return; }
  if (+gsap.getProperty(el, "opacity") < 0.02) return;
  gsap.to(el, { ...to, opacity: 0, duration: 0.38, ease: "power2.in" });
}

function setSceneClass(name, inst) {
  if (inst) { hud.classList.add("instant"); }
  hud.classList.remove("sc-none", "sc-summons", "sc-throne", "sc-chronicle", "sc-trial", "sc-verdict", "sc-unmask");
  hud.classList.add(`sc-${name || "none"}`);
  if (inst) { void hud.offsetWidth; requestAnimationFrame(() => hud.classList.remove("instant")); }
}

// ------------------------------------------------------------------ captions
// Words reveal on the wall clock at a speaking pace (characters per second, plus a breath after
// punctuation). Doom's leading word carries an emerald ember that cools as the next one lands.
// While Doom's words are revealing (his voice), music and ambience are ducked.
const CAP_PACE = { doom: { cps: 15, stop: 0.32, comma: 0.16 }, player: { cps: 19, stop: 0.18, comma: 0.08 } };
const WORD_IN = 0.3, EMBER = 0.9;
function setCaption(speaker, text, inst) {
  const box = $("#caption"), tx = $("#cap-text");
  const wasOn = hud.classList.contains("cap-on");
  box.classList.toggle("doom", speaker === "doom");
  box.classList.toggle("player", speaker !== "doom");
  $("#cap-who span").textContent = speaker === "doom" ? "Doom" : "You";
  const para = document.createElement("p");
  cap.words = []; cap.at = [];
  const pace = CAP_PACE[speaker === "doom" ? "doom" : "player"];
  let t = 0;
  String(text).split(/\s+/).filter(Boolean).forEach((word, i) => {
    if (i) para.appendChild(document.createTextNode(" "));
    const w = document.createElement("span"); w.className = "w"; w.textContent = word;
    para.appendChild(w); cap.words.push(w); cap.at.push(t);
    t += (word.length + 1) / pace.cps + (/[.!?]$/.test(word) ? pace.stop : /[,;:]$/.test(word) ? pace.comma : 0);
  });
  tx.replaceChildren(para);
  cap.speaker = speaker; cap.text = text;
  cap.start = performance.now() / 1000;
  cap.end = (cap.at.length ? cap.at[cap.at.length - 1] : 0) + 0.5;
  cap.shown = 0; cap.done = 0;
  hud.classList.add("cap-on");
  if (inst) { cap.words.forEach(w => w.classList.add("done")); cap.shown = cap.done = cap.words.length; cap.start -= cap.end + 1; return; }
  gsap.killTweensOf(box);
  if (!wasOn) gsap.fromTo(box, { y: 24 }, { y: 0, duration: 0.7, ease: "back.out(1.6)", onStart: () => gsap.delayedCall(0.28, () => { audio.lock(0.8); flashSeam(box); }) });
  else { gsap.fromTo(box, { y: 4 }, { y: 0, duration: 0.4, ease: "power2.out" }); flashSeam(box); }
}
const slotEl = $("#avatar-slot");
let speakingNow = false;
function updateCaption(now) {
  const doom = cap.speaker === "doom", el = now - cap.start;
  const words = cap.words || [];
  for (let i = cap.done || 0; i < words.length; i++) {
    const w = words[i], age = el - cap.at[i];
    if (age < 0) break;
    if (i >= cap.shown) { cap.shown = i + 1; if (doom) audio.tick(0.45); }
    const p = Math.min(1, age / WORD_IN);
    const e = doom ? Math.max(0, 1 - age / EMBER) : 0;
    if (p >= 1 && e <= 0) { w.classList.add("done"); w.style.cssText = ""; if (i === cap.done) cap.done = i + 1; continue; }
    const ease = 1 - Math.pow(1 - p, 3);
    let css = `opacity:${ease.toFixed(3)};transform:translateY(${(6 * (1 - ease)).toFixed(2)}px)`;
    if (e > 0) {
      const k = e * e;
      css += `;color:rgb(${Math.round(230 - 60 * k)},${Math.round(239 + 16 * k)},${Math.round(234 - 26 * k)});text-shadow:0 0 ${(3 + 14 * k).toFixed(1)}px rgba(67,255,166,${(0.75 * k).toFixed(3)}),0 0 2px rgba(190,255,225,${(0.5 * k).toFixed(3)})`;
    }
    w.style.cssText = css;
  }
  const speaking = LIVE ? liveVoice : doom && el >= 0 && el < (cap.end || 0);
  if (speaking !== speakingNow) { speakingNow = speaking; slotEl.classList.toggle("speaking", speaking); audio.duck(speaking); }
}

// ------------------------------------------------------------------ chapter HUD
// Title etched in emerald light: the outline draws stroke by stroke, then the face fills.
// Driven by GSAP (wall clock), not CSS keyframes, so it is correct even when frames are slow.
function fitTitle() {
  // the carved title keeps one size; a long one is condensed slightly rather than shrunk
  const t = $("#ch-title text"); t.removeAttribute("textLength"); t.removeAttribute("lengthAdjust");
  try { const w = t.getComputedTextLength(); if (w > 556) { t.setAttribute("textLength", "556"); t.setAttribute("lengthAdjust", "spacingAndGlyphs"); } } catch {}
}
function etchTitle(inst) {
  const t = $("#ch-title text");
  fitTitle();
  gsap.killTweensOf(t);
  if (inst) { gsap.set(t, { strokeDasharray: 420, strokeDashoffset: 0, fillOpacity: 1, strokeWidth: 1.1, stroke: "#43ffa6" }); return; }
  gsap.set(t, { strokeDasharray: 420, strokeDashoffset: 420, fillOpacity: 0, strokeWidth: 1.6, stroke: "#c8ffe4" });
  gsap.to(t, { strokeDashoffset: 0, duration: 1.4, ease: "power2.inOut", delay: 0.45 });
  gsap.to(t, { fillOpacity: 1, strokeWidth: 1.1, stroke: "#43ffa6", duration: 0.9, ease: "power1.out", delay: 1.5 });
}
function showChapterHud(id, inst) {
  const i = CHAPTERS.findIndex(c => c.id === id); if (i < 0) return;
  const c = CHAPTERS[i];
  const plate = $("#chapter-plate");
  const apply = () => {
    $("#ch-num").textContent = `Chapter ${ROMAN[i]}`;
    $("#ch-of").textContent = `of ${ROMAN[CHAPTERS.length - 1]}`;
    const svg = $("#ch-title"); $("text", svg).textContent = c.title;
    etchTitle(inst);
    $("#ch-line").textContent = c.line;
    if (!inst) gsap.fromTo("#ch-line", { opacity: 0, x: -10 }, { opacity: 1, x: 0, duration: 1.2, delay: 1.2 });
    else gsap.set("#ch-line", { opacity: 1, x: 0 });
  };
  if (inst || gsap.getProperty(plate, "opacity") < 0.05) { apply(); plateIn(plate, inst); }
  else { gsap.killTweensOf(plate); gsap.to(plate, { x: 60, opacity: 0, duration: 0.35, ease: "power2.in", onComplete: () => { apply(); plateIn(plate, false); } }); }
  rail.seen.add(id);
  setRail(id, inst);
}
function setRail(id, inst) {
  const r = $("#chapter-rail"), nodes = $$("#chapter-rail .n");
  const wasLive = r.classList.contains("live"), moved = rail.on !== id;
  r.classList.add("live");
  nodes.forEach(n => { n.classList.toggle("on", n.dataset.id === id); n.classList.toggle("seen", rail.seen.has(n.dataset.id)); });
  // emerald fill runs from chapter I to the current chapter
  // emerald fill from chapter I's marker to the current one (six equal columns; no layout read)
  const i = Math.max(0, nodes.findIndex(n => n.dataset.id === id));
  $(".fill", r).style.width = `calc((100% - 48px) / 6 * ${i})`;
  if (!inst && moved && wasLive) gsap.delayedCall(0.5, () => audio.railTick());
  rail.on = id;
}
function showMapHud(on, inst) {
  const plate = $("#chapter-plate");
  // the map is not a chapter: the rail keeps the current chapter marked but steps back
  $("#chapter-rail").classList.toggle("dim", on);
  if (on) {
    gsap.killTweensOf(plate);
    const go = () => {
      $("#ch-num").textContent = "Survey"; $("#ch-of").textContent = "Terrain";
      $("#ch-title text").textContent = "Latveria"; etchTitle(inst);
      $("#ch-line").textContent = MAP_MARKERS.map(m => m.label).join("  ·  ");
      gsap.set("#ch-line", { opacity: 1, x: 0 });
      plateIn(plate, inst);
    };
    if (inst) go(); else gsap.to(plate, { x: 60, opacity: 0, duration: 0.35, onComplete: go });
  } else if (ST.chapter) showChapterHud(ST.chapter, inst);
  else plateOut(plate, inst);
}

// ------------------------------------------------------------------ trial HUD
function askHud(text, seconds, inst) {
  const q = $("#question");
  q.classList.remove("v-wrong", "v-right", "v-partial", "warn");
  $("#q-verdict").textContent = "";
  const qi = QUESTIONS.findIndex(x => x.id === ST.question);
  const qn = ST.q_number > 0 ? ST.q_number : Math.max(0, qi) + 1;
  $("#q-id").textContent = `Question ${ROMAN[qn - 1] || qn}${ST.q_total > 0 ? ` of ${ROMAN[ST.q_total - 1] || ST.q_total}` : ""}`;
  $("#q-answer").textContent = ""; $("#question").classList.remove("has-answer");
  const tx = $("#q-text"); tx.textContent = "";
  const words = String(text).split(" ");
  tx.innerHTML = words.map(w => `<span class="qw" style="display:inline-block">${w}</span>`).join(" ");
  const qw = $$(".qw", tx);
  if (inst) gsap.set(qw, { opacity: 1, y: 0 });
  else { gsap.set(qw, { opacity: 0, y: 6 }); gsap.to(qw, { opacity: 1, y: 0, duration: 0.45, stagger: 0.09, delay: 0.9, ease: "power2.out" }); }
  plateIn(q, inst, { from: { y: -64 }, pitch: 0.9 });
  $("#q-sec").textContent = String(seconds); qSecShown = null;
}
function judgeHud(verdict, step, inst) {
  const q = $("#question");
  q.classList.remove("v-wrong", "v-right", "v-partial", "warn");
  q.classList.add(`v-${verdict}`);
  $("#q-verdict").textContent = verdict === "wrong" ? "Wrong" : verdict === "right" ? "Right" : "Partial";
  if (!inst && verdict === "wrong") { gsap.fromTo(q, { x: -16 }, { x: 0, duration: 0.6, ease: "elastic.out(1.2, 0.3)" }); flashSeam(q); }
  if (!inst) gsap.fromTo("#q-verdict", { opacity: 0, x: 16 }, { opacity: 1, x: 0, duration: 0.5, ease: "back.out(1.8)" });
  setDoombotHud(step, inst ? 0 : 2.2);
}
function setDoombotHud(step, delay = 0) {
  const apply = () => { $$("#doombot-track .pips b").forEach((b, i) => b.classList.toggle("on", i < step)); $("#db-step").textContent = String(step); };
  if (delay) gsap.delayedCall(delay, () => { apply(); audio.alarm(); }); else apply();
}

// ------------------------------------------------------------------ refuse
function refuseHud(request, inst) {
  const R = $("#refuse"), dim = $("#refuse-dim"), req = $("#req"), rig = $(".rig", R), top = $(".shutter.top", R), bot = $(".shutter.bot", R);
  const seal = $("#seal"), den = $("#denied"), hot = $("#seam-hot"), sparks = $("#sparks");
  gsap.killTweensOf([R, dim, req, rig, top, bot, seal, den, hot]);
  sparks.innerHTML = "";
  if (inst) { R.classList.remove("live"); gsap.set(dim, { opacity: 0 }); return; }
  $("#req-text").textContent = request;
  R.classList.add("live");
  gsap.set(R, { opacity: 1 });
  gsap.set(rig, { scale: 1.32, rotationX: 16, z: 120, transformPerspective: 1500 });
  gsap.set(top, { yPercent: -125 }); gsap.set(bot, { yPercent: 125 });
  gsap.set(seal, { opacity: 0, scale: 2.6, rotationX: 0 }); gsap.set(den, { opacity: 0, y: 14 }); gsap.set(hot, { opacity: 0 });
  const tl = gsap.timeline();
  tl.fromTo(req, { opacity: 0, scale: 0.94 }, { opacity: 1, scale: 1.04, duration: 0.8, ease: "power1.in" }, 0);
  gsap.set(den, { opacity: 0 });
  const jit = { v: 0 };
  tl.to(jit, { v: 1, duration: 0.9, ease: "none", onUpdate: () => { const a = jit.v * 14; $("#req-text").style.textShadow = `${(Math.random() - 0.5) * a}px 0 rgba(255,40,40,.7), ${(Math.random() - 0.5) * a}px 0 rgba(40,160,255,.7)`; req.style.clipPath = Math.random() < jit.v * 0.5 ? `inset(${Math.random() * 60}% 0 ${Math.random() * 30}% 0)` : ""; } }, 0);
  tl.add(() => { audio.glitch(0.9); audio.slam(0.62); }, 0.1);
  tl.to(dim, { opacity: 1, duration: 0.9, ease: "power2.in" }, 0.2);
  // the shutters fall in from above/below and toward the viewer; the rig rights itself on impact
  tl.to(top, { yPercent: 0, duration: 0.26, ease: "power4.in" }, 0.7);
  tl.to(bot, { yPercent: 0, duration: 0.26, ease: "power4.in" }, 0.7);
  tl.to(rig, { scale: 1, rotationX: 0, z: 0, duration: 0.26, ease: "power4.in" }, 0.7);
  tl.add(() => { req.style.clipPath = ""; gsap.set(req, { opacity: 0 }); }, 0.96);
  tl.add(() => {
    gsap.set(hot, { opacity: 1, scaleY: 2.2, filter: "brightness(1.8)" });
    gsap.to(hot, { scaleY: 1, filter: "brightness(1)", duration: 0.6, ease: "power2.out" });
    gsap.to(hot, { opacity: 0.55, duration: 3.2, delay: 0.6, ease: "power1.out" });
    for (let i = 0; i < 26; i++) {
      const sp = document.createElement("i"); sparks.appendChild(sp);
      const dir = Math.random() < 0.5 ? -1 : 1, x0 = (Math.random() - 0.5) * 700;
      gsap.fromTo(sp, { x: x0, y: 0, opacity: 1, scale: 1 + Math.random() }, { x: x0 + dir * (60 + Math.random() * 220), y: (Math.random() - 0.35) * 160 + 90, opacity: 0, scale: 0.3, duration: 0.5 + Math.random() * 0.7, ease: "power2.out" });
    }
  }, 0.96);
  tl.fromTo(rig, { y: 0 }, { y: 7, duration: 0.05, yoyo: true, repeat: 5, ease: "none" }, 0.97);
  tl.to(seal, { opacity: 1, scale: 1, duration: 0.18, ease: "power4.in" }, 1.0);
  tl.fromTo(seal, { filter: "brightness(2.4)" }, { filter: "brightness(1)", duration: 1.4, ease: "power2.out" }, 1.18);
  tl.to(den, { opacity: 1, y: 0, duration: 0.6, ease: "back.out(1.7)", onStart: () => gsap.delayedCall(0.2, () => { audio.lock(0.9); flashSeam(den); }) }, 1.45);
  tl.to([R, dim], { opacity: 0, duration: 0.9, ease: "power2.in" }, 5.6);
  tl.add(() => R.classList.remove("live"), 6.5);
}

// ------------------------------------------------------------------ labels per frame
// Tags follow their 3D anchor but never land on the interface: reserved zones are the player
// controls, the chapter dock, the avatar frame, the caption band and the question plate (read
// from the layout, in design units). Each tag tries its preferred side of the anchor, then the
// mirrored sides, then nudged positions; it takes the first free spot, or the one with the least
// overlap.
// Cost: layout is read only when a tag is actually on screen, and only while the layout can be
// moving (a few seconds after any action, a resize, a caption or control change: plates slide
// and the avatar/caption bands transition). Otherwise the last measured rects are reused. All
// reads happen before this frame's style writes, and a style is written only when it changed.
const GAP = 16;
let placed = [];
let layoutDirtyUntil = 0, zonesStale = true;
const tagState = new Map();   // el -> { w, h, tr, op, pts, lop }
function markLayoutDirty(sec = 3.5) { layoutDirtyUntil = Math.max(layoutDirtyUntil, performance.now() + sec * 1000); zonesStale = true; }
function zoneOf(el, pad = GAP) {
  const r = el.getBoundingClientRect();
  if (!r.width || !r.height) return null;
  return { x: r.left / S - pad, y: r.top / S - pad, w: r.width / S + 2 * pad, h: r.height / S + 2 * pad };
}
const ZONE_EL = { controls: $("#controls"), dock: $("#chapter-dock"), avatar: $("#avatar-slot"), caption: $("#caption"), question: $("#question"), suggest: $("#suggest") };
const chapterPlateEl = $("#chapter-plate");
const zoneCache = { controls: null, dock: null, avatar: null, caption: null, question: null, suggest: null };
let zoneMask = -1;
function zoneMaskNow() {
  let m = 1;   // controls: always
  if (+gsap.getProperty(chapterPlateEl, "opacity") > 0.02) m |= 2;
  if (hud.classList.contains("sc-chronicle") || hud.classList.contains("sc-trial") || hud.classList.contains("sc-throne")) m |= 4;
  if (hud.classList.contains("cap-on") && PC.captions_on) m |= 8;
  if (+gsap.getProperty(ZONE_EL.question, "opacity") > 0.02) m |= 16;
  if (+gsap.getProperty(ZONE_EL.suggest, "opacity") > 0.02) m |= 32;
  return m;
}
function reservedZones(now) {
  const m = zoneMaskNow();
  if (zonesStale || m !== zoneMask || now < layoutDirtyUntil) {
    zoneCache.controls = zoneOf(ZONE_EL.controls);
    zoneCache.dock = m & 2 ? zoneOf(ZONE_EL.dock) : null;
    zoneCache.avatar = m & 4 ? zoneOf(ZONE_EL.avatar) : null;
    zoneCache.caption = m & 8 ? zoneOf(ZONE_EL.caption) : null;
    zoneCache.question = m & 16 ? zoneOf(ZONE_EL.question) : null;
    zoneCache.suggest = m & 32 ? zoneOf(ZONE_EL.suggest) : null;
    zoneMask = m; zonesStale = false;
  }
  placed.length = 0;
  for (const k in zoneCache) if (zoneCache[k]) placed.push(zoneCache[k]);
}
function tagOf(el) { let st = tagState.get(el); if (!st) { st = { w: 0, h: 0, tr: "", op: "", pts: "", lop: "" }; tagState.set(el, st); } return st; }
function setOp(el, st, key, v) { const s = typeof v === "number" ? (v >= 1 ? "1" : v <= 0 ? "0" : v.toFixed(3)) : v; if (st[key] !== s) { st[key] = s; el.style.opacity = s; } }
// A hidden tag's leader also loses its geometry, so it cannot be seen whatever its opacity or a
// running opacity transition says (the fade-out happens before this, while show ramps down).
function hideTag(el, leader) {
  const st = tagOf(el);
  setOp(el, st, "op", 0);
  if (leader) { setOp(leader, st, "lop", 0); if (st.pts !== "") { st.pts = ""; leader.setAttribute("points", ""); } }
}
// scene change / seek: every tag and leader off at once, written unconditionally
function hideAllTags() {
  tagState.clear();
  for (const [el, leader] of [[focusLabelEl, focusLeaderEl], ...MK.map(m => [m.el, m.leader])]) {
    if (el) el.style.opacity = "0";
    if (leader) { leader.style.opacity = "0"; leader.setAttribute("points", ""); }
    if (el) { const st = tagOf(el); st.op = "0"; st.lop = "0"; st.pts = ""; }
  }
}
const overlap = (a, b) => Math.max(0, Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x)) * Math.max(0, Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y));
const cands = Array.from({ length: 16 }, () => ({ x: 0, y: 0, w: 0, h: 0 }));
function placeTag(el, p, show, dx, dy, leader) {
  const st = tagOf(el), w = st.w, h = st.h;
  const x = p.x / S, y = p.y / S;
  const W = HUD_W, H = HUD_H;
  let n = 0;
  const cand = (cx, cy) => { const c = cands[n++]; c.x = Math.min(W - w - 48, Math.max(48, cx)); c.y = Math.min(H - 48 - h, Math.max(48, cy)); c.w = w; c.h = h; };
  const right = x + Math.abs(dx), left = x - Math.abs(dx) - w, up = y - Math.abs(dy) - h / 2, down = y + Math.abs(dy) - h / 2;
  const x0 = dx >= 0 ? right : left, x1 = dx >= 0 ? left : right, y0 = dy <= 0 ? up : down, y1 = dy <= 0 ? down : up;
  cand(x0, y0); cand(x1, y0); cand(x0, y1); cand(x1, y1);
  for (let k = 1; k <= 3; k++) { cand(x0, y - h / 2 - k * (h + GAP)); cand(x0, y - h / 2 + k * (h + GAP)); cand(x1, y - h / 2 - k * (h + GAP)); cand(x1, y - h / 2 + k * (h + GAP)); }
  let best = null, bestCost = Infinity;
  for (let i = 0; i < n; i++) {
    const c = cands[i];
    let cost = 0;
    for (let j = 0; j < placed.length; j++) cost += overlap(c, placed[j]);
    cost += Math.hypot(c.x + w / 2 - (x + dx), c.y + h / 2 - (y + dy)) * 0.001;   // tie-break: stay near the preferred spot
    if (cost < bestCost) { bestCost = cost; best = c; }
    if (cost < 1) break;
  }
  const lx = best.x, ly = best.y;
  placed.push({ x: lx - 8, y: ly - 8, w: w + 16, h: h + 16 });
  const tr = `translate(${lx.toFixed(1)}px, ${ly.toFixed(1)}px)`;
  if (st.tr !== tr) { st.tr = tr; el.style.transform = tr; }
  setOp(el, st, "op", show);
  if (leader) {
    const ax = lx + (lx + w / 2 > x ? 0 : w), ay = ly + h / 2;
    const pts = `${x.toFixed(1)},${y.toFixed(1)} ${(x + (ax - x) * 0.55).toFixed(1)},${ay.toFixed(1)} ${ax.toFixed(1)},${ay.toFixed(1)}`;
    if (st.pts !== pts) { st.pts = pts; leader.setAttribute("points", pts); }
    setOp(leader, st, "lop", show);
  }
}
const focusShow = { v: 0 };
const focusLabelEl = $("#focus-label"), focusLeaderEl = $("#focus-leader"), qSecEl = $("#q-sec"), questionEl = $("#question");
const MK_OFF = { castle: [-260, -90], capital: [120, -70], border: [120, 30] };
const MK = MAP_MARKERS.map(m => ({ id: m.id, el: $(`.mk-label[data-id="${m.id}"]`), leader: $(`.mk-leader[data-id="${m.id}"]`), off: MK_OFF[m.id] || [120, -70] }));
for (const el of [focusLabelEl, ...MK.map(m => m.el)]) if (el) { el.style.left = "0px"; el.style.top = "0px"; }
let qSecShown = null;
const timedOut = new Set();
// The countdown ran out on screen with no verdict yet: tell the brain at once (it waits for
// this), once per question. Checked every frame and on the 33 ms wall-clock tick.
function checkTimeout(left = world.countdownLeft()) {
  if (left === 0 && ST.scene === "trial" && ST.question && !ST.verdict && !timedOut.has(ST.question)) {
    timedOut.add(ST.question);
    emitEvent({ event: "question_timed_out", payload: { question_id: ST.question } });
  }
}
const shownTags = [];   // [el, projected, show, dx, dy, leader] reused each frame
function updateLabels() {
  const now = performance.now();
  // read phase: which tags are on screen, then (only if any) the layout they must avoid
  let k = 0;
  const want = (el, wp, show, dx, dy, leader) => {
    if (!el) return;
    if (!wp || show < 0.01) { hideTag(el, leader); return; }
    const p = world.project(wp);
    if (p.behind) { hideTag(el, leader); return; }
    const e = shownTags[k] || (shownTags[k] = [null, null, 0, 0, 0, null]);
    e[0] = el; e[1] = p; e[2] = show; e[3] = dx; e[4] = dy; e[5] = leader; k++;
  };
  want(focusLabelEl, world.focusAnchor(), focusShow.v, 140, -110, focusLeaderEl);
  const mapOn = ST.map === "latveria";
  for (const m of MK) want(m.el, mapOn ? world.markerWorld(m.id) : null, mapOn ? world.markerShow(m.id) : 0, m.off[0], m.off[1], m.leader);
  if (k) {
    const measure = now < layoutDirtyUntil;
    reservedZones(now);
    for (let i = 0; i < k; i++) { const st = tagOf(shownTags[i][0]); if (measure || !st.w) { st.w = shownTags[i][0].offsetWidth; st.h = shownTags[i][0].offsetHeight; } }
    // write phase
    for (let i = 0; i < k; i++) { const e = shownTags[i]; placeTag(e[0], e[1], e[2], e[3], e[4], e[5]); }
  }
  const left = world.countdownLeft();
  checkTimeout(left);
  if (left != null) { const s = Math.ceil(left); if (s !== qSecShown) { qSecShown = s; const str = String(s); if (qSecEl.textContent !== str) { qSecEl.textContent = str; if (s <= 4) { questionEl.classList.add("warn"); audio.tick(1.4); } } } }
}

// ------------------------------------------------------------------ avatar slot placement
// Per-scene rects live in style.css (#hud.sc-* #avatar-slot). In the throne scene, if the world
// exposes avatarRect() (the seat region projected through the live camera, CSS px), the slot
// follows it every frame so it stays seated at every aspect and during camera moves.
function layoutAvatar() {
  try { placeAvatar(); } catch (e) { /* a missing or changed world hook must never break the frame */ }
}
const avLast = { on: false, w: "", h: "", l: "", b: "" };
function placeAvatar() {
  const el = slotEl;
  const r = (ST.scene === "throne" || ST.scene === "verdict") && typeof world.avatarRect === "function" ? world.avatarRect() : null;
  if (!r || !r.visible || !(r.h > 0)) {
    if (avLast.on) { avLast.on = false; avLast.w = avLast.h = avLast.l = avLast.b = ""; el.classList.remove("anchored"); el.style.left = el.style.bottom = el.style.width = el.style.height = ""; hud.style.removeProperty("--av-l"); markLayoutDirty(1.8); }
    return;
  }
  // the world reports the seat region through the live camera; the slot sits exactly on it.
  // Only changed values are written (a still camera costs no style work).
  if (!avLast.on) { avLast.on = true; el.classList.add("anchored"); }
  const w = `${(r.w / S).toFixed(1)}px`, h = `${(r.h / S).toFixed(1)}px`, l = `${(r.x / S).toFixed(1)}px`;
  const b = `${Math.max(48 + 136 + 16, HUD_H - (r.y + r.h) / S).toFixed(1)}px`;
  let moved = false;
  if (w !== avLast.w) { avLast.w = w; el.style.width = w; moved = true; }
  if (h !== avLast.h) { avLast.h = h; el.style.height = h; moved = true; }
  if (l !== avLast.l) { avLast.l = l; el.style.left = l; moved = true; }
  if (b !== avLast.b) { avLast.b = b; el.style.bottom = b; moved = true; }
  if (moved) hud.style.setProperty("--av-l", l);   // the suggest strip keeps left of the seat
  if (moved) zonesStale = true;
}

document.fonts?.ready?.then(() => markLayoutDirty(1));

// ------------------------------------------------------------------ dispatch
const SCENES = new Set(["summons", "throne", "chronicle", "trial", "verdict", "unmask"]);
const clamp01 = v => Math.max(0, Math.min(1, +v || 0));
const H = {
  enter_scene(a, inst) {
    if (!SCENES.has(a.scene)) return console.warn("[doom] unknown scene", a.scene);
    // the summons already began locally at Enter (the hall moves while the call connects):
    // the brain's own enter_scene summons then only confirms it
    const already = a.scene === "summons" && localSummons && ST.scene === "summons";
    localSummons = false;
    ST.scene = a.scene;
    if (a.scene !== "unmask") { screens.clearUnmask(); if (!already) world.enterScene(a.scene === "verdict" ? "throne" : a.scene, inst); }
    else screens.peel(inst);
    if (a.scene !== "verdict") screens.uncrown(inst);
    screens.closeBargain(inst);
    if (a.scene !== "chronicle") hideAllTags();   // tags only live on the chronicle table
    setSceneClass(a.scene, inst);
    if (!inst && !already) audio.whoosh(a.scene === "summons" ? 6 : 3, 1);
    const plate = $("#chapter-plate"), q = $("#question"), db = $("#doombot-track");
    if (a.scene === "chronicle") { if (ST.chapter) showChapterHud(ST.chapter, inst); }
    else plateOut(plate, inst);
    if (a.scene === "trial") { plateIn(db, inst, { delay: inst ? 0 : 2.2, pitch: 0.7 }); setDoombotHud(ST.doombot_step); }
    else { plateOut(db, inst); plateOut(q, inst, { y: -40 }); }
    if (a.scene !== "chronicle") $("#chapter-rail").classList.remove("live");
  },
  camera(a, inst) { world.cameraShot(a.shot, a.seconds, inst); },
  caption(a, inst) {
    const speaker = a.speaker === "doom" ? "doom" : "player";
    ST.caption = { speaker: a.speaker, text: String(a.text ?? "") };
    setCaption(speaker, ST.caption.text, inst);
    if (!inst) { if (speaker === "doom") { sessionLog.doomStarted(); sessionLog.doomSaid(ST.caption.text); sessionLog.doomStopped(); } else { sessionLog.you(ST.caption.text); sessionLog.youStopped(); } }
  },
  set_address(a, inst) {
    ST.address_as = String(a.address_as ?? "").trim().slice(0, 40);
    if (!ST.address_as) return;
    screens.address(ST.address_as, inst);
    crowd.now(ST.address_as, true);
  },
  offer_bargain(a, inst) { screens.bargain(String(a.price ?? ""), String(a.hint ?? ""), inst); },
  close_bargain(a, inst) { screens.settleBargain(a.accepted === true, inst); },
  crown(a, inst) {
    const f = { address_as: String(a.address_as || ST.address_as || "").slice(0, 40), title: String(a.title ?? ""), score: Math.max(0, a.score | 0), total: Math.max(1, a.total | 0) };
    ST.crown = f;
    if (ST.scene !== "verdict") { ST.scene = "verdict"; world.enterScene("throne", inst); setSceneClass("verdict", inst); plateOut($("#chapter-plate"), inst); plateOut($("#doombot-track"), inst); plateOut($("#question"), inst, { y: -40 }); }
    screens.crown(f, inst);
    if (!inst && LIVE) crowd.crowned(f);
  },
  crowd_announce(a) { crowd.announce(String(a.text ?? ""), a.address_as ?? null); },
  unmask(a, inst) {
    if (ST.scene !== "unmask") H.enter_scene({ scene: "unmask" }, inst);
    screens.unmask(inst);
  },
  dismiss(a, inst) { endSession("dismiss", inst); },
  // things the visitor can say: 0-3 short phrases, [] hides them. Never in the trial, the
  // scroll, the Verdict or the Unmasking: a list arriving there is dropped.
  suggest(a, inst) {
    const list = Array.isArray(a.phrases) ? a.phrases : [];
    const phrases = list.map(p => String(p ?? "").trim().replace(/^["'\u201C\u2018]+|["'\u201D\u2019]+$/g, "").trim().slice(0, 60)).filter(Boolean).slice(0, 3);
    if (phrases.length && suggestBlocked()) { console.info("[doom] suggest dropped here", ST.scene); ST.suggestions = []; screens.suggest([], inst); return; }
    ST.suggestions = phrases;
    screens.suggest(phrases, inst);
  },
  show_chapter(a, inst) {
    if (!CHAPTERS.some(c => c.id === a.chapter_id)) return console.warn("[doom] unknown chapter", a.chapter_id);
    ST.chapter = a.chapter_id; ST.focus = null;
    world.showChapter(a.chapter_id, inst);
    if (ST.map !== "latveria") showChapterHud(a.chapter_id, inst);
    gsap.to(focusShow, { v: 0, duration: inst ? 0 : 0.3 });
  },
  focus(a, inst) {
    const pid = a.part_id ?? null;
    const ch = CHAPTERS.find(c => c.id === ST.chapter);
    if (pid !== null && (!ch || !ch.parts.includes(pid))) { console.warn("[doom] unknown part", pid); }
    ST.focus = pid;
    world.focus(pid, inst);
    if (pid) {
      $("#focus-label .name").textContent = pid;
      gsap.killTweensOf(focusShow);
      if (inst) focusShow.v = 1; else gsap.fromTo(focusShow, { v: 0 }, { v: 1, duration: 0.6, delay: 1.2, onStart: () => { audio.ping(); flashSeam($("#focus-label")); } });
    } else { gsap.killTweensOf(focusShow); if (inst) focusShow.v = 0; else gsap.to(focusShow, { v: 0, duration: 0.4 }); }
  },
  map(a, inst) {
    const on = a.view === "latveria";
    if (!on && a.view !== "off") return console.warn("[doom] unknown map view", a.view);
    ST.map = on ? "latveria" : "off";
    if (on) { ST.focus = null; gsap.killTweensOf(focusShow); focusShow.v = 0; }
    world.mapView(ST.map, inst);
    if (!on && ST.scene === "chronicle") world.cameraShot("table", 2.4, inst);
    showMapHud(on, inst);
  },
  refuse(a, inst) { world.refuse(inst); refuseHud(String(a.request ?? ""), inst); },
  mood(a, inst) {
    ST.mood = { anger: clamp01(a.anger), amusement: clamp01(a.amusement), respect: clamp01(a.respect) };
    world.setMood(ST.mood, inst);
    audio.setMood(ST.mood);
  },
  ask_question(a, inst) {
    ST.question = a.question_id ?? null; ST.verdict = null;
    ST.q_number = a.number | 0; ST.q_total = a.total | 0;
    screens.closeBargain(inst);
    const secs = +a.seconds || 15;
    world.ask(secs, inst, () => audio.clank(0.4, 1.6));
    askHud(String(a.text ?? ""), secs, inst);
    if (!inst) audio.build(0.8);
  },
  judge_answer(a, inst) {
    // a timeout is judged as wrong on screen (the rune breaks, the Doombot steps)
    const verdict = a.verdict === "timeout" ? "wrong" : a.verdict;
    a = { ...a, verdict };
    ST.verdict = a.verdict; ST.doombot_step = Math.max(0, Math.min(3, (a.doombot_step | 0)));
    world.judge(a.verdict, ST.doombot_step, inst);
    judgeHud(a.verdict, ST.doombot_step, inst);
    if (a.correct_answer && a.verdict !== "right") { $("#q-answer").textContent = String(a.correct_answer); $("#question").classList.add("has-answer"); }
    if (!inst && a.verdict === "right") audio.chime(true);
  },
  end() { player.playing = false; },
};

const NO_SUGGEST_SCENES = new Set(["trial", "verdict", "unmask"]);
function suggestBlocked() { return NO_SUGGEST_SCENES.has(ST.scene) || screens.blocksSuggest; }
// every frame: a list on screen when the room moves somewhere hints do not belong goes away
function syncSuggest() { if (ST.suggestions.length && suggestBlocked()) { ST.suggestions = []; screens.suggest([], false); } }

function dispatch(action, opts = {}) {
  try {
    if (!action || typeof action !== "object") { console.warn("[doom] bad action", action); return; }
    const h = H[action.action];
    if (!h) { console.warn("[doom] unknown action", action.action); return; }
    if (opts.instant !== true && action.action !== "caption" && action.action !== "end") { const { action: name, ...fields } = action; sessionLog.action(name, fields); }
    h(action, opts.instant === true);
    markLayoutDirty();   // plates slide, bands transition: re-measure label zones for a while
    audio.setHolo(ST.scene === "chronicle" && (ST.chapter || ST.map === "latveria") ? 1 : ST.scene === "trial" && ST.question ? 0.6 : 0);
  } catch (e) { console.warn("[doom] action failed", action?.action, e); }
}

// ------------------------------------------------------------------ timeline
const player = { playing: false, t0: 0, idx: 0 };
function fire(e, inst = false) {
  if (e.beat) window.dispatchEvent(new CustomEvent("doom:beat", { detail: { id: e.beat } }));
  const { t, beat, ...action } = e;
  dispatch(action, { instant: inst });
}
function resetAll() {
  player.playing = false;
  gsap.globalTimeline.clear();
  world.reset();
  ST = initial();
  rail.seen = new Set();
  cap.words = []; cap.at = []; cap.shown = 0; cap.done = 0; cap.speaker = null; $("#cap-text").innerHTML = ""; hud.classList.remove("cap-on");
  audio.duck(false); speakingNow = false; slotEl.classList.remove("speaking");
  hideAllTags(); markLayoutDirty(); adaptHold(20);
  hud.classList.add("instant"); setSceneClass(null, true);
  for (const el of $$("#chapter-plate, #question, #doombot-track, .tag")) gsap.set(el, { opacity: 0, x: 0, y: 0 });
  $("#chapter-rail").classList.remove("live");
  $$("#chapter-rail .n").forEach(n => n.classList.remove("on", "seen")); rail.on = null; $("#chapter-rail").classList.remove("dim");
  gsap.set("#denied", { opacity: 0 });
  $("#refuse").classList.remove("live"); gsap.set("#refuse-dim", { opacity: 0 });
  focusShow.v = 0;
  $("#question").classList.remove("v-wrong", "v-right", "v-partial", "warn");
  setDoombotHud(0);
  $("#q-answer").textContent = ""; $("#question").classList.remove("has-answer");
  screens.reset();
  localSummons = false; timedOut.clear();
  hideGate();
}
function play() { resetAll(); player.playing = true; player.idx = 0; player.t0 = performance.now() / 1000; }
function seek(id) {
  const i = TIMELINE.findIndex(e => e.beat === id);
  if (i < 0) { console.warn("[doom] unknown beat", id); return; }
  resetAll();
  for (let j = 0; j < i; j++) fire(TIMELINE[j], true);
  fire(TIMELINE[i], false);
  // keep playing from the beat, like a scrubber
  player.idx = i + 1; player.t0 = performance.now() / 1000 - TIMELINE[i].t; player.playing = true;
}
function tickPlayer(now) {
  if (!player.playing) return;
  const t = now - player.t0;
  while (player.playing && player.idx < TIMELINE.length && TIMELINE[player.idx].t <= t) fire(TIMELINE[player.idx++]);
  if (player.idx >= TIMELINE.length) player.playing = false;
}

// ------------------------------------------------------------------ gate, input, test panel
function hideGate() { $("#gate").classList.add("gone"); }
function unlockAudio() { if (MUTE) return; audio.start(); audio.setMood(ST.mood); }
$("#enter").addEventListener("click", (e) => {
  e.preventDefault();
  if (!canEnter()) { gsap.fromTo("#gate-consent", { x: -10 }, { x: 0, duration: 0.6, ease: "elastic.out(1.2, 0.3)" }); audio.clank(0.4, 0.7); return; }
  unlockAudio();
  const g = $("#gate");
  const fade = g.cloneNode(true); fade.id = "gate-fade"; fade.querySelector("#enter")?.removeAttribute("id");
  fade.querySelector("#gate-consent")?.remove();
  document.body.appendChild(fade);
  if (LIVE) startSession(); else play();   // hides the real gate; the clone fades out over the opening shot
  gsap.to(fade, { opacity: 0, duration: 1.6, ease: "power2.inOut", onComplete: () => fade.remove() });
});

// ------------------------------------------------------------------ live session
// Enter: the hall starts the summons at once (the dolly plays while the call connects), the
// session log restarts, and the call is asked for. Everything after is the brain's.
let sessionOn = false, sessionTimer = null, failTimer = null;
const SESSION_CAP_S = 9 * 60;   // the brain closes at ~6 min; this only catches a call that never does
function startSession() {
  resetAll();
  sessionLog.reset();
  sessionOn = true;
  $("#gate-error").textContent = "";
  H.enter_scene({ scene: "summons" }, false);
  localSummons = true;
  if (PC.mic_muted) { PC.mic_muted = false; renderControls(); }
  stopAttract();
  sessionLog.call("connecting");
  crowd.now(null, true);
  busEmit("enter", undefined);
  sessionTimer?.kill();
  sessionTimer = gsap.delayedCall(SESSION_CAP_S, () => endSession("time cap"));
}
function callConnected() { sessionLog.call("connected"); }
// The call failed or dropped: say so on the gate, and go back to it.
function callFailed(message) {
  if (!sessionOn) { $("#gate-error").textContent = message || "Could not reach Doom. Press Enter to try again."; return; }
  sessionLog.call(`ended: ${message || "the call dropped"}`);
  failTimer?.kill();
  failTimer = gsap.delayedCall(1.5, () => { endSession("call failed"); $("#gate-error").textContent = message || "The call dropped. Press Enter to try again."; });
}
function hostReset() {
  if (!sessionOn) return;
  emitEvent({ event: "host_reset", payload: {} });
  // the brain may dismiss on its own; the screen does not wait on it
  gsap.delayedCall(0.8, () => endSession("host reset"));
}
// dismiss: the session is over on screen. The room fades back to the gate over the storm
// (the attract loop) and the next visitor can press Enter. The call is ended by Call.tsx:
// after a dismiss, once Doom has finished his goodbye; otherwise at once.
function endSession(reason, inst) {
  if (!sessionOn && LIVE) return;
  sessionOn = false;
  sessionTimer?.kill(); failTimer?.kill();
  sessionLog.call(`over: ${reason}`);
  crowd.now(null, false);
  if (LIVE) busEmit("ended", { reason });
  liveVoice = false; botTurnOpen = false;
  const g = $("#gate");
  const back = () => {
    resetAll();
    g.classList.remove("gone");
    if (LIVE) startAttract();
  };
  if (inst || !LIVE) { back(); return; }
  // fade to black over the last frame, then the gate carves in again
  const veil = document.createElement("div"); veil.id = "veil"; document.body.appendChild(veil);
  gsap.fromTo(veil, { opacity: 0 }, { opacity: 1, duration: 1.4, ease: "power2.in", onComplete: () => { back(); gsap.to(veil, { opacity: 0, duration: 1.2, delay: 0.2, onComplete: () => veil.remove() }); } });
  audio.whoosh(3, 0.8);
}
// attract loop: while the gate waits for the next visitor, the storm keeps striking
let attract = null;
function startAttract() {
  stopAttract();
  const next = () => { attract = gsap.delayedCall(8 + Math.random() * 7, () => { try { world.strike(0.6 + Math.random() * 0.5); } catch {} next(); }); };
  next();
}
function stopAttract() { attract?.kill(); attract = null; }

// ------------------------------------------------------------------ live captions
// Doom's words arrive as they are spoken (the call's spoken-text events); each one etches in
// as it lands, with the same ember as the look-dev reveal. A reply that would overflow the
// band's two lines turns the page. The visitor's words arrive as transcripts, interim then
// final; the band shows them as they firm up.
let liveVoice = false, botTurnOpen = false;
function liveSpeaking(on) {
  liveVoice = on && sessionOn;
  if (!sessionOn) return;
  if (on) sessionLog.doomStarted();
  else { botTurnOpen = false; sessionLog.doomStopped(); }
}
function freshCaption(speaker) {
  setCaption(speaker, "", false);
  cap.end = 0;
}
function appendWords(text, pace) {
  const tx = $("#cap-text"); let para = tx.firstElementChild;
  if (!para) { para = document.createElement("p"); tx.appendChild(para); }
  const el = performance.now() / 1000 - cap.start;
  const words = text.split(/\s+/).filter(Boolean);
  let t = Math.max(el, cap.at.length ? cap.at[cap.at.length - 1] : el);
  const added = [];
  for (const word of words) {
    if (para.childNodes.length) para.appendChild(document.createTextNode(" "));
    const w = document.createElement("span"); w.className = "w"; w.textContent = word;
    para.appendChild(w); cap.words.push(w); cap.at.push(t); added.push(w);
    t += pace ? (word.length + 1) / pace.cps + (/[.!?]$/.test(word) ? pace.stop : /[,;:]$/.test(word) ? pace.comma : 0) : 0.06;
  }
  cap.end = t + 0.5;
  return added;
}
function overflowing() { const p = $("#cap-text p"); return !!p && p.scrollHeight > p.clientHeight + 2; }
function liveBotText(text) {
  if (!text.trim() || !sessionOn) return;
  sessionLog.doomSaid(text);
  if (!botTurnOpen || cap.speaker !== "doom") { botTurnOpen = true; freshCaption("doom"); }
  const sentence = /\s/.test(text.trim());   // a sentence at once: reveal it at a speaking pace
  appendWords(text, sentence ? CAP_PACE.doom : null);
  if (overflowing()) { freshCaption("doom"); appendWords(text, sentence ? CAP_PACE.doom : null); }
}
function liveUserStarted() { if (sessionOn) screens.dimSuggest(); }
let userShown = 0;
function liveUserText(text, final) {
  const s = text.trim();
  if (!s || !sessionOn) return;
  if (final) sessionLog.you(s);
  // a new turn of the visitor's: a fresh band; an interim update: the same band, rewritten,
  // with the words already shown kept still
  if (cap.speaker !== "player" || botTurnOpen) { botTurnOpen = false; freshCaption("player"); userShown = 0; }
  const shown = Math.min(userShown, cap.shown);
  const tx = $("#cap-text"); tx.replaceChildren(document.createElement("p"));
  cap.words = []; cap.at = []; cap.shown = 0; cap.done = 0;
  const added = appendWords(s, null);
  added.forEach((w, i) => { if (i < shown) { w.classList.add("done"); cap.at[i] = -10; } });
  while (overflowing() && cap.words.length > 1) { const w = cap.words.shift(); cap.at.shift(); w.nextSibling?.remove(); w.remove(); }
  userShown = cap.words.length;
  if (final) userShown = 0;
}
document.addEventListener("pointerdown", () => { if ($("#gate").classList.contains("gone") && !audio.on) unlockAudio(); }, { passive: true });

// player controls
function renderControls() {
  const m = $("#mic-toggle"), c = $("#captions-toggle");
  m.classList.toggle("off", PC.mic_muted); m.setAttribute("aria-pressed", String(PC.mic_muted));
  m.setAttribute("aria-label", PC.mic_muted ? "Unmute microphone" : "Mute microphone");
  $(".lbl", m).textContent = PC.mic_muted ? "Mic off" : "Mic";
  c.classList.toggle("off", !PC.captions_on); c.setAttribute("aria-pressed", String(PC.captions_on));
  c.setAttribute("aria-label", PC.captions_on ? "Hide captions" : "Show captions");
  hud.classList.toggle("caps-off", !PC.captions_on);
  markLayoutDirty(1);
  $("#controls").classList.toggle("lit", PC.mic_muted);
}
$("#mic-toggle").addEventListener("click", (e) => {
  e.stopPropagation(); PC.mic_muted = !PC.mic_muted; renderControls(); audio.clank(0.5, PC.mic_muted ? 0.8 : 1.2);
  // the call turns the microphone itself off (Call.tsx); the brain hears why the room went quiet
  emitEvent({ event: "mic_muted", payload: { muted: PC.mic_muted } });
});
$("#captions-toggle").addEventListener("click", (e) => { e.stopPropagation(); PC.captions_on = !PC.captions_on; renderControls(); audio.clank(0.5, PC.captions_on ? 1.2 : 0.8); });
renderControls();

const tp = $("#testpanel");
function buildPanel() {
  const samples = [
    { action: "enter_scene", scene: "summons" }, { action: "enter_scene", scene: "throne" }, { action: "enter_scene", scene: "chronicle" }, { action: "enter_scene", scene: "trial" },
    { action: "camera", shot: "wide", seconds: 2 }, { action: "camera", shot: "close", seconds: 2 }, { action: "camera", shot: "table", seconds: 2 }, { action: "camera", shot: "orbit", seconds: 3 },
    { action: "caption", speaker: "doom", text: "Doom will remember it." }, { action: "caption", speaker: "player", text: "Call me Ananya." },
    ...CHAPTERS.map(c => ({ action: "show_chapter", chapter_id: c.id })),
    { action: "focus", part_id: "machine" }, { action: "focus", part_id: null },
    { action: "map", view: "latveria" }, { action: "map", view: "off" },
    { action: "refuse", request: "Show Reed Richards", reason: "Doom will not give that man the screen." },
    { action: "mood", anger: 0.9, amusement: 0, respect: 0 }, { action: "mood", anger: 0.1, amusement: 0.2, respect: 0.8 },
    { action: "ask_question", question_id: "q1", text: QUESTIONS[0].text, seconds: 15 },
    { action: "judge_answer", question_id: "q1", verdict: "wrong", doombot_step: 1 }, { action: "judge_answer", question_id: "q1", verdict: "right", doombot_step: 1 },
    { action: "set_address", address_as: "Ananya" },
    { action: "ask_question", question_id: "q2", text: "Who wields the hammer Mjolnir?", seconds: 20, number: 2, total: 5 },
    { action: "judge_answer", question_id: "q2", verdict: "timeout", doombot_step: 2, correct_answer: "Thor" },
    { action: "offer_bargain", price: "Kneel, and say that Doom is the greatest mind alive.", hint: "He is a god of thunder." },
    { action: "close_bargain", accepted: true }, { action: "close_bargain", accepted: false },
    { action: "enter_scene", scene: "unmask" },
    { action: "enter_scene", scene: "verdict" },
    { action: "crown", title: "Iron Scholar of Latveria", address_as: "Ananya", score: 4, total: 5 },
    { action: "crowd_announce", text: "Ananya has proven worthy. Doom names her Iron Scholar.", address_as: "Ananya" },
    { action: "unmask" },
    { action: "suggest", phrases: ["Ask about Reed Richards", "Show me Latveria", "Test me"] }, { action: "suggest", phrases: ["Tell me about the mask"] }, { action: "suggest", phrases: [] },
    { action: "dismiss" },
    { action: "end" },
  ];
  tp.innerHTML = `<h4>Beats</h4>${BEATS.map(b => `<button data-beat="${b}">${b}</button>`).join("")}<button data-play>play</button><h4>Performance</h4>` +
    `<button data-stats>stats</button>` + ["auto", ...TIER_NAMES].map(q => `<button data-q="${q}">quality: ${q}</button>`).join("") + `<h4>Actions</h4>` +
    samples.map((s, i) => `<button data-i="${i}">${s.action}${s.scene ? " " + s.scene : s.shot ? " " + s.shot : s.chapter_id ? " " + s.chapter_id : s.view ? " " + s.view : s.speaker ? " " + s.speaker : s.verdict ? " " + s.verdict : s.accepted !== undefined ? " " + s.accepted : s.part_id !== undefined ? " " + s.part_id : s.anger !== undefined ? " " + s.anger : s.phrases ? ` ${s.phrases.length}` : ""}</button>`).join("") +
    `<h4>Court</h4><button data-crowd>open crowd window</button><button data-clearboard>clear leaderboard</button><button data-hostreset>host reset</button>`;
  tp.addEventListener("click", (e) => {
    const b = e.target.closest("button"); if (!b) return;
    if ("stats" in b.dataset) { setStats(!STATS); return; }
    if (b.dataset.q) { setQuality(b.dataset.q); return; }
    if ("crowd" in b.dataset) { window.open(`${location.pathname}#crowd`, "doom-crowd", "popup,width=1280,height=720"); return; }
    if ("clearboard" in b.dataset) { crowd.clearBoard(); return; }
    if ("hostreset" in b.dataset) { hostReset(); return; }
    unlockAudio();
    if (b.dataset.beat) seek(b.dataset.beat);
    else if ("play" in b.dataset) play();
    else { hideGate(); dispatch(samples[+b.dataset.i]); }
  });
}
buildPanel();
// Quality from the panel, remembered for this tab. low: switch now (world.setLow). Any other
// tier is built at load (pixel ratio, MSAA, textures, haze), so it reloads; auto reloads only if
// the current tier was forced or the light profile is on.
let qChoice = Q_FORCED || "auto";
function setQuality(q) {
  if (q === qChoice) return;
  const prev = qChoice;
  qChoice = q;
  ssSet("doom.quality", q === "auto" ? null : q);
  if (Q.has("quality") || HASH.has("quality")) { console.info("[doom] quality is fixed by the URL; remove ?quality= / #quality= to change it here"); }
  if (q === "low") { AUTO_Q_ALLOWED = false; autoQ.on = false; if (!world.isLow) try { world.setLow(true); } catch (e) { console.info("[doom] setLow failed", e); } }
  else if (q === "auto" && prev !== "low" && !world.isLow && !world.profile?.forced) { AUTO_Q_ALLOWED = true; }
  else { location.reload(); return; }
  renderPerfButtons();
}
function renderPerfButtons() {
  const sb = tp.querySelector("[data-stats]"); if (sb) { sb.classList.toggle("on", !!STATS); sb.textContent = STATS ? "stats: on" : "stats: off"; }
  for (const b of tp.querySelectorAll("[data-q]")) b.classList.toggle("on", b.dataset.q === qChoice);
}
const togglePanel = () => { tp.hidden = !tp.hidden; };
window.addEventListener("keydown", (e) => { if ((e.key === "d" || e.key === "D") && !e.metaKey && !e.ctrlKey) togglePanel(); });
window.addEventListener("touchstart", (e) => { if (e.touches.length === 3) { e.preventDefault(); togglePanel(); } }, { passive: false });

// ------------------------------------------------------------------ adaptive resolution
// Real-GPU path only (the software renderer keeps a fixed size so verifier screenshots are
// stable). Frame time = time between frames, sampled in ~0.5 s windows (stalls over 250 ms,
// hidden tabs and the frames right after a seek or a resize are ignored).
//  - Down fast: two ~0.5 s windows in a row under 55 fps (or one under 25 fps) cut the scale
//    in proportion to the miss (pixels cost ~ scale^2), 5 to 20 % per step, never below 0.6.
//  - Up slow: 4 s of steady 57+ fps with no frame over 25 ms steps up by 0.05, to 1.0.
//  - Hysteresis: a scale that had to be left because it was slow is not tried again for 15 s,
//    then 30, 60 ... (max 2 min).
//  - If the floor is no faster than where the descent began, pixels are not the bottleneck
//    (CPU, or a 30 Hz display / low-power cap): the scale goes back and the controller stops
//    stepping down for 60 s.
//  - At the floor, faster but still under ~28 fps for 3 s: the existing light profile
//    (world.setLow) takes over, unless ?quality= was given. ?adaptive=0 turns it off.
let AUTO_Q_ALLOWED = !Q_FORCED;
const ADAPT = { on: false, s: 1, floor: 0.6, ceil: 1, acc: 0, n: 0, worst: 0, slow: 0, good: 0, floorSlow: 0, hold: 30, failed: {}, cool: {}, top: null, noDownUntil: 0 };
function adaptInit() {
  ADAPT.on = !world.soft && typeof world.setResolutionScale === "function" && Q.get("adaptive") !== "0";
}
function adaptHold(frames = 20) { ADAPT.hold = Math.max(ADAPT.hold, frames); ADAPT.acc = ADAPT.n = ADAPT.worst = 0; }
function adaptSet(s, now) {
  s = Math.round(Math.min(ADAPT.ceil, Math.max(ADAPT.floor, s)) * 20) / 20;
  if (s === ADAPT.s) return false;
  try { world.setResolutionScale(s); } catch (e) { ADAPT.on = false; console.info("[doom] setResolutionScale failed; adaptive resolution off", e); return false; }
  ADAPT.s = s; adaptHold(12); ADAPT.slow = ADAPT.good = 0;
  return true;
}
function adaptFrame(dt, now) {
  if (!ADAPT.on || autoQ.on) return;          // the one-shot auto quality check measures first
  if (ADAPT.hold > 0) { ADAPT.hold--; return; }
  if (dt > 250 || document.hidden) return;
  ADAPT.acc += dt; ADAPT.n++; if (dt > ADAPT.worst) ADAPT.worst = dt;
  if (ADAPT.acc < 500) return;
  const avg = ADAPT.acc / ADAPT.n, worst = ADAPT.worst;
  ADAPT.acc = ADAPT.n = ADAPT.worst = 0;
  const s = ADAPT.s;
  if (avg > 18.2) {                            // under 55 fps
    ADAPT.good = 0; ADAPT.slow++;
    if (!ADAPT.top) ADAPT.top = { s, ms: avg };   // where the descent started, and how slow it was
    if (s <= ADAPT.floor) {
      // at the floor and still under ~28 fps for 3 s: the light profile takes over
      if (avg > 36) {
        if (++ADAPT.floorSlow >= 6 && AUTO_Q_ALLOWED && !world.isLow) {
          ADAPT.floorSlow = 0; world.setLow(); adaptHold(30);
          console.info(`[doom] ${(1000 / avg).toFixed(1)} fps at scale ${s}: switched to quality=low`);
        }
        return;
      }
      ADAPT.floorSlow = 0;
      // if fewer pixels did not make frames faster, pixels are not the bottleneck (CPU, or a
      // display / low-power cap): go back to where the descent began and stop trying a while
      if (ADAPT.slow >= 2 && avg >= ADAPT.top.ms * 0.93) {
        ADAPT.noDownUntil = now + 60000;
        const back = ADAPT.top.s; ADAPT.top = null; adaptSet(back, now);
      }
      return;
    }
    if (now < ADAPT.noDownUntil) return;
    if (ADAPT.slow >= 2 || avg > 40) {
      const k = Math.min(0.95, Math.max(0.8, Math.sqrt(16.7 / avg)));
      const key = s.toFixed(2);
      ADAPT.cool[key] = Math.min(120000, (ADAPT.cool[key] || 7500) * 2);
      ADAPT.failed[key] = now + ADAPT.cool[key];
      adaptSet(Math.min(s - 0.05, s * k), now);
    }
  } else if (avg < 17.4 && worst < 25) {       // steady 57+ fps
    ADAPT.slow = 0; ADAPT.floorSlow = 0; ADAPT.top = null;
    if (++ADAPT.good >= 8 && s < ADAPT.ceil) {
      ADAPT.good = 0;
      const next = Math.round((s + 0.05) * 20) / 20;
      if ((ADAPT.failed[next.toFixed(2)] || 0) <= now) adaptSet(next, now);
    }
  } else { ADAPT.slow = 0; ADAPT.good = Math.max(0, ADAPT.good - 1); }
}

// ------------------------------------------------------------------ ?stats=1 overlay
// Top-right, created only with the flag (never in screenshots otherwise). Refreshed twice a
// second; every number covers the last second, except draw calls/lights/programs (last frame).
// on with ?stats=1 (local) or #stats (the hosted artifact keeps a plain hash), or from the test panel
let STATS = null, statsWarmMs = null;
function setStats(on) {
  if (on && !STATS) { STATS = createStats(); if (statsWarmMs != null) STATS.warm(statsWarmMs); }
  else if (!on && STATS) { STATS.el.remove(); STATS = null; }
  renderPerfButtons();
}
const statsWanted = () => Q.get("stats") === "1" || new URLSearchParams(location.hash.replace(/^#/, "")).has("stats");
window.addEventListener("hashchange", () => setStats(statsWanted()));
function createStats() {
  const el = document.createElement("div"); el.id = "stats"; el.setAttribute("aria-hidden", "true");
  document.body.appendChild(el);
  const N = 512, dts = new Float32Array(N), cpus = new Float32Array(N), ts = new Float64Array(N);
  let head = 0, count = 0, lastDraw = 0, warmMs = null, gpu = "";
  const row = (k, v, bad) => `${k.padEnd(8)}${bad ? `<span class="bad">${v}</span>` : `<b>${v}</b>`}`;
  function lightsFallback() { let n = 0; world.scene.traverse(o => { if (o.isLight && o.visible && !o.isAmbientLight && !o.isHemisphereLight) n++; }); return n; }
  function draw(now) {
    let n = 0, sum = 0, worst = 0, cpu = 0;
    for (let i = 0; i < count; i++) { const j = (head - 1 - i + N) % N; if (now - ts[j] > 1000) break; n++; sum += dts[j]; cpu += cpus[j]; if (dts[j] > worst) worst = dts[j]; }
    const avg = n ? sum / n : 0, fps = n ? 1000 * n / Math.max(1, sum) : 0;
    let st = null;
    try { st = typeof world.stats === "function" ? world.stats() : null; } catch {}
    const info = world.renderer.info;
    const calls = st?.calls ?? info.render.calls, lights = st?.lights ?? lightsFallback(), programs = st?.programs ?? info.programs?.length ?? 0;
    const pf = world.profile, tierName = pf ? pf.tier : world.isLow ? "low" : "high";
    const tier = `${tierName}${world.isLow && tierName !== "low" && tierName !== "minimal" ? "→low" : ""}${world.soft ? " soft" : ""}${AUTO_Q_ALLOWED ? "" : " fixed"}`;
    const scale = typeof world.setResolutionScale === "function" ? `${ADAPT.s.toFixed(2)}${ADAPT.on ? "" : " fixed"}` : "n/a";
    el.innerHTML = [
      row("fps", fps.toFixed(0), fps < 50),
      row("ms", `${avg.toFixed(1)} avg ${worst.toFixed(0)} max`, worst > 33),
      row("cpu ms", (n ? cpu / n : 0).toFixed(1), false),
      row("calls", String(calls) + (st ? "" : "*"), calls > 150),
      st?.tris != null ? row("tris", `${(st.tris / 1000).toFixed(0)}k`, false) : row("tris", `${(info.render.triangles / 1000).toFixed(0)}k*`, false),
      row("lights", String(lights), lights > 4),
      st?.transparent != null ? row("transp", String(st.transparent), st.transparent > 60) : "",
      row("shaders", String(programs), false),
      row("res", `${scale} ×${world.renderer.getPixelRatio().toFixed(2)}`, false),
      row("tier", tier, world.isLow),
      pf ? row("route", `msaa${pf.settings.msaa} ${pf.settings.target} ${pf.settings.holoBlend}`, pf.settings.holoBlend !== "max") : "",
      pf ? row("class", pf.gpuClass, false) : "",
      warmMs != null ? row("warm-up", `${(warmMs / 1000).toFixed(1)} s`, false) : "",
      gpu ? row("gpu", gpu, false) : "",
    ].filter(Boolean).join("\n");
  }
  try { const gl = world.renderer.getContext(), ext = gl.getExtension("WEBGL_debug_renderer_info"); gpu = String(ext ? gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER)).replace(/^ANGLE \(|\)$/g, "").slice(0, 34); } catch {}
  return {
    el,
    warm(ms) { warmMs = ms; },
    sample(dt, cpuMs, now) {
      if (dt < 5000) { dts[head] = dt; cpus[head] = cpuMs; ts[head] = now; head = (head + 1) % N; if (count < N) count++; }
      if (now - lastDraw > 500) { lastDraw = now; draw(now); }
    },
  };
}

// ------------------------------------------------------------------ loop
let lastFrameMs = 16, lastLoopAt = 0, prevFrameAt = 0;
const autoQ = { on: AUTO_Q_ALLOWED && !world.soft, n: 0, t0: 0 };
function schedule() {
  // on a software rasteriser, leave the browser idle time between frames (screenshots, input)
  if (world.soft && lastFrameMs > 120) setTimeout(() => requestAnimationFrame(loop), Math.min(1500, lastFrameMs * 0.6));
  else requestAnimationFrame(loop);
}
// wall-clock fallback for when frames are slow: the timeline and caption reveal keep time
setInterval(() => { const t = performance.now(); tickPlayer(t / 1000); if (t - lastLoopAt > 100) updateCaption(t / 1000); if (live) checkTimeout(); }, 33);
function loop() {
  if (window.__pause) { prevFrameAt = 0; requestAnimationFrame(loop); return; }
  const t0 = performance.now(), now = t0 / 1000;
  const dt = prevFrameAt ? t0 - prevFrameAt : 16.7; prevFrameAt = t0;
  tickPlayer(now);
  if (!frozen) world.frame();
  updateLabels();      // reads layout (only when tags show), then writes
  updateCaption(now);  // writes only
  layoutAvatar();      // writes only when the seat moved
  syncSuggest();
  if (readyResolve) { live = true; readyResolve(true); readyResolve = null; while (pending.length) pending.shift()(); }
  lastFrameMs = performance.now() - t0; lastLoopAt = t0 + lastFrameMs;
  // auto quality: if the first ~60 frames (after warm-up) average under 30 fps, switch to the light profile
  if (autoQ.on) {
    autoQ.n++;
    if (autoQ.n === 15) autoQ.t0 = performance.now();
    if (autoQ.n === 75) {
      const fps = 60000 / (performance.now() - autoQ.t0);
      autoQ.on = false;
      if (fps < 30) { world.setLow(); adaptHold(30); console.info(`[doom] ${fps.toFixed(1)} fps: switched to quality=low`); }
    }
  }
  adaptFrame(dt, t0);
  if (STATS) STATS.sample(dt, lastFrameMs, t0);
  schedule();
}

// ------------------------------------------------------------------ warm-up, then go live
// Every material of every scene compiles while the gate shows (world.warmup, when the world has
// it). The render loop starts after, so nothing compiles in the middle of the show. A warm-up
// that hangs is not allowed to hold the page: after a deadline the loop starts anyway (the
// verifier needs ready within 20 s of load).
async function goLive() {
  const t = performance.now();
  if (typeof world.warmup === "function") {
    const deadline = Math.max(4000, 16000 - performance.now());
    const onProgress = (p) => { if (Number.isFinite(+p)) prog.ext = Math.min(1, Math.max(0, +p)); };
    let timer = 0;
    try {
      const done = await Promise.race([
        Promise.resolve(world.warmup(onProgress)).then(() => true),
        new Promise(r => { timer = setTimeout(() => r(false), deadline); }),
      ]);
      if (!done) console.info(`[doom] warm-up still running after ${(deadline / 1000).toFixed(0)} s; starting anyway`);
    } catch (e) { console.info("[doom] warm-up failed; starting cold", e); }
    clearTimeout(timer);
  }
  statsWarmMs = performance.now() - t; STATS?.warm(statsWarmMs);
  progStage(0.95, 0.05, 300);
  adaptInit();
  if (Q.get("autoplay") === "1" && !LIVE) pending.push(() => { hideGate(); play(); });
  if (LIVE) pending.push(startAttract);
  pending.push(gateWarm);
  requestAnimationFrame(loop);
}
setStats(statsWanted());
goLive();
}
