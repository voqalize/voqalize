// The screens the look-dev did not have, in its forged system: the address plate
// (set_address), the bargain scroll (offer_bargain), the Verdict crest (crown), the
// Unmasking replay (unmask), the "Try saying" strip (suggest) and the host's sigil. Every plate arrives the way the
// look-dev's do (slide, overshoot, lock with a strike and a seam flash) through the
// helpers doom.js hands in.
import { gsap } from "gsap";
import { drawCrest, crestFontsReady, crestUrl, qrSvg } from "../crest.ts";
import { sessionLog } from "../sessionLog.ts";

const $ = (s, r = document) => r.querySelector(s);
const esc = (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const fmtT = (t) => { const m = Math.floor(t / 60), s = t - m * 60; return `${String(m).padStart(2, "0")}:${s.toFixed(1).padStart(4, "0")}`; };
const fields = (d) => d ? Object.entries(d).map(([k, v]) => `<i>${esc(k)}</i> ${esc(v === null ? "null" : typeof v === "string" ? `"${v}"` : JSON.stringify(v))}`).join("  ") : "";

export function createScreens({ hud, audio, plateIn, plateOut, flashSeam, emit, freeze, pauseCountdown }) {
  const addrEl = $("#address"), addrName = $("#addr-name");
  const barg = $("#bargain"), bPrice = $("#b-price"), bHint = $("#b-hint"), bHintBox = $(".b-hint", barg);
  const verdictEl = $("#verdict"), crestCanvas = $("#crest-canvas"), qrBox = $("#v-qr-code");
  const um = $("#unmask"), umRows = $("#um-rows"), umStats = $("#um-stats");
  let addrTimer = null, bargainState = null, replay = null;

  // ---------------------------------------------------------------- set_address
  function address(name, inst) {
    addrName.textContent = name;
    addrName.classList.remove("carve"); void addrName.offsetWidth; addrName.classList.add("carve");
    addrEl.classList.add("live");
    plateIn(addrEl, inst, { from: { y: -48 }, pitch: 1.1 });
    if (!inst) gsap.delayedCall(1.1, () => audio.chime(true));
    addrTimer?.kill();
    addrTimer = gsap.delayedCall(inst ? 0.01 : 6.5, () => { plateOut(addrEl, false, { y: -32 }); });
  }

  // ---------------------------------------------------------------- offer_bargain / close_bargain
  // The scroll unrolls between two iron rollers. The hint is not on the page until the
  // bargain is accepted: on screen (a tap, sent as bargain_answered) or by voice (the
  // brain's close_bargain). close_bargain also echoes a tap and auto-declines a scroll left
  // open when the question is judged. The trial's countdown holds while the scroll is open.
  const SEALED = "Sealed by Doom until you accept.";
  function bargain(price, hint, inst) {
    bPrice.textContent = price;
    bHint.textContent = SEALED;
    bHintBox.classList.add("sealed"); bHintBox.classList.remove("open");
    barg.classList.remove("answered", "accepted", "declined");
    barg.classList.add("live");
    bargainState = { answered: null, hint };
    pauseCountdown(true);
    const vel = $(".vellum", barg), top = $(".roller.top", barg), bot = $(".roller.bot", barg);
    gsap.killTweensOf([barg, vel, top, bot]);
    gsap.set(barg, { opacity: 1 });
    if (inst) { gsap.set(vel, { clipPath: "inset(0% 0 0% 0)" }); gsap.set([top, bot], { y: 0 }); return; }
    const tl = gsap.timeline();
    tl.fromTo(barg, { y: -40, opacity: 0 }, { y: 0, opacity: 1, duration: 0.5, ease: "power2.out" }, 0);
    tl.fromTo(vel, { clipPath: "inset(50% 0 50% 0)" }, { clipPath: "inset(0% 0 0% 0)", duration: 1.1, ease: "power3.inOut" }, 0.35);
    tl.fromTo(top, { y: 260 }, { y: 0, duration: 1.1, ease: "power3.inOut" }, 0.35);
    tl.fromTo(bot, { y: -260 }, { y: 0, duration: 1.1, ease: "power3.inOut" }, 0.35);
    tl.add(() => { audio.clank(0.55, 0.9); flashSeam(vel); }, 1.35);
  }
  let closeTimer = null;
  // settle the scroll: shows the answer, reveals the hint on accept, rolls up after a beat
  function settleBargain(accepted, inst) {
    if (!bargainState || bargainState.answered === accepted) return;
    bargainState.answered = accepted;
    barg.classList.remove("accepted", "declined");
    barg.classList.add("answered", accepted ? "accepted" : "declined");
    closeTimer?.kill();
    if (accepted) {
      bHint.textContent = bargainState.hint;
      bHintBox.classList.remove("sealed"); bHintBox.classList.add("open");
      if (!inst) { audio.chime(true); flashSeam($(".vellum", barg)); }
      closeTimer = gsap.delayedCall(inst ? 0.01 : 6, () => closeBargain(false));
    } else {
      bHint.textContent = SEALED;
      bHintBox.classList.add("sealed"); bHintBox.classList.remove("open");
      if (!inst) audio.clank(0.5, 0.7);
      closeTimer = gsap.delayedCall(inst ? 0.01 : 0.8, () => closeBargain(false));
    }
  }
  function answerBargain(accepted) {
    if (!bargainState || bargainState.answered !== null) return;
    emit({ event: "bargain_answered", payload: { accepted } });
    settleBargain(accepted, false);
  }
  function closeBargain(inst) {
    pauseCountdown(false);
    if (!barg.classList.contains("live")) return;
    bargainState = null;
    closeTimer?.kill(); closeTimer = null;
    const vel = $(".vellum", barg), top = $(".roller.top", barg), bot = $(".roller.bot", barg);
    gsap.killTweensOf([barg, vel, top, bot]);
    if (inst) { barg.classList.remove("live"); gsap.set(barg, { opacity: 0 }); return; }
    const tl = gsap.timeline({ onComplete: () => barg.classList.remove("live") });
    tl.to(vel, { clipPath: "inset(50% 0 50% 0)", duration: 0.7, ease: "power3.in" }, 0);
    tl.to(top, { y: 200, duration: 0.7, ease: "power3.in" }, 0);
    tl.to(bot, { y: -200, duration: 0.7, ease: "power3.in" }, 0);
    tl.to(barg, { opacity: 0, y: -30, duration: 0.35, ease: "power2.in" }, 0.6);
  }
  $("#b-accept").addEventListener("click", (e) => { e.stopPropagation(); answerBargain(true); });
  $("#b-decline").addEventListener("click", (e) => { e.stopPropagation(); answerBargain(false); });

  // ---------------------------------------------------------------- crown (the Verdict)
  let crownSeq = 0;
  async function crown(f, inst) {
    const seq = ++crownSeq;
    verdictEl.setAttribute("aria-label", `${f.address_as}, ${f.title}, ${f.score} of ${f.total}`);
    $("#v-name").textContent = f.address_as;
    $("#v-title").textContent = f.title;
    $("#v-score").textContent = `${f.score} of ${f.total}`;
    qrBox.innerHTML = qrSvg(crestUrl(f));
    drawCrest(crestCanvas, f);   // at once, in whatever face is loaded; again when the faces are
    crestFontsReady().then(() => { if (seq === crownSeq) drawCrest(crestCanvas, f); });
    verdictEl.classList.add("live");
    plateIn(verdictEl, inst, { from: { x: 96 }, pitch: 0.8 });
    if (inst) return;
    gsap.fromTo(crestCanvas, { scale: 1.08, filter: "brightness(2.2) sepia(.6)" }, { scale: 1, filter: "brightness(1) sepia(0)", duration: 1.6, delay: 0.5, ease: "power2.out" });
    gsap.fromTo(".v-qr", { opacity: 0, y: 12 }, { opacity: 1, y: 0, duration: 0.6, delay: 1.6, ease: "back.out(1.6)" });
    gsap.delayedCall(0.6, () => audio.chime(true));
    gsap.delayedCall(1.2, () => audio.clank(0.8, 0.6));
  }
  function uncrown(inst) {
    verdictEl.classList.remove("live");
    plateOut(verdictEl, inst, { x: 48 });
  }

  // ---------------------------------------------------------------- unmask
  // The room stops (the last frame holds), drains of colour and peels away to the bare
  // grid; then the page replays its own log of this audience, compressed into ~20 s.
  // enter_scene "unmask" peels the room; the unmask action that follows replays the log
  let peeled = false;
  function peel(inst) {
    if (peeled) return false;
    peeled = true;
    freeze(true, inst);
    closeBargain(true); uncrown(true);
    return true;
  }
  function unmask(inst) {
    if (um.classList.contains("live")) return;
    const fresh = peel(inst);
    um.classList.add("live");
    const log = sessionLog.entries();
    const doomTurns = log.filter(e => e.kind === "doom" && e.latency != null);
    const lat = doomTurns.map(e => e.latency).sort((a, b) => a - b);
    const med = lat.length ? lat[Math.floor(lat.length / 2)] : null;
    const dur = log.length ? log[log.length - 1].t : 0;
    const nAct = log.filter(e => e.kind === "action").length;
    umStats.innerHTML = [
      ["Audience", fmtT(dur).replace(/\.\d$/, "")],
      ["Your turns", String(log.filter(e => e.kind === "you").length)],
      ["Actions on screen", String(nAct)],
      ["Median reply", med == null ? "–" : `${med.toFixed(2)} s`],
    ].map(([k, v]) => `<div><b>${esc(v)}</b><span>${esc(k)}</span></div>`).join("");
    umRows.innerHTML = "";
    const rows = log.map(e => {
      const li = document.createElement("li");
      li.className = `k-${e.kind}`;
      const who = e.kind === "you" ? "You" : e.kind === "doom" ? "Doom" : e.kind === "action" ? "Action" : e.kind === "event" ? "Event" : "Call";
      const lat = e.kind === "doom" && e.latency != null ? `<em>${e.latency.toFixed(2)} s</em>` : "";
      const body = e.kind === "action" || e.kind === "event" ? `<code>${esc(e.text)}</code> <span class="f">${fields(e.data)}</span>` : esc(e.text);
      li.innerHTML = `<time>${fmtT(e.t)}</time><b>${who}</b>${lat}<p>${body}</p>`;
      return { t: e.t, li };
    });
    const span = Math.max(1, dur), budget = Math.min(20, Math.max(6, rows.length * 0.45));
    replay?.kill();
    const panels = [$(".um-head", um), $(".um-log", um)];
    if (inst) { rows.forEach(r => umRows.appendChild(r.li)); gsap.set(panels, { opacity: 1, x: 0, y: 0 }); return; }
    gsap.set(panels, { opacity: 0 });
    replay = gsap.timeline({ delay: fresh ? 2.4 : 0.3 });
    replay.add(() => { plateIn(panels[0], false, { from: { x: -64 } }); }, 0);
    replay.add(() => { plateIn(panels[1], false, { from: { x: 64 }, pitch: 0.9 }); }, 0.25);
    rows.forEach((r, i) => replay.add(() => {
      umRows.appendChild(r.li);
      r.li.classList.add("in");
      audio.tick(r.li.classList.contains("k-action") ? 1.3 : 0.6);
      const box = umRows.parentElement; box.scrollTop = box.scrollHeight;
    }, 0.9 + (r.t / span) * budget + i * 0.001));
  }
  function clearUnmask() {
    replay?.kill(); replay = null;
    um.classList.remove("live");
    umRows.innerHTML = "";
    if (peeled) freeze(false, true);
    peeled = false;
  }

  // ---------------------------------------------------------------- suggest
  // A small forged strip of things the visitor can SAY, just above the caption band (or in
  // its place while captions are off). Phrases lock in one by one; a new list crossfades
  // over the old; the visitor starting to speak dims it. Never a button: no pointer events,
  // no key shapes, a mic glyph and the words in quotes. doom.js keeps it out of the trial,
  // the scroll, the Verdict and the Unmasking.
  const sgRow = $("#suggest-row"), sgEl = $("#suggest");
  let sgShown = [];
  function suggest(phrases, inst) {
    const same = phrases.length === sgShown.length && phrases.every((p, i) => p === sgShown[i]);
    if (same && (phrases.length === 0 || !sgRow.classList.contains("dim"))) return;
    sgShown = phrases;
    sgRow.classList.remove("dim");
    if (same) return;   // the same list again only lifts the dim
    // the current list is the last one; an earlier one is still fading out of a crossfade
    const lists = [...sgEl.querySelectorAll(".sg-list")], old = lists[lists.length - 1];
    gsap.killTweensOf([sgEl, ...sgEl.querySelectorAll(".sg-list, .sg-p")]);
    gsap.set(sgEl, { clearProps: "width" }); gsap.set(old.querySelectorAll(".sg-p"), { opacity: 1, x: 0, clearProps: "filter" });
    for (const l of lists) if (l !== old) l.remove();
    if (!phrases.length) {
      if (inst || +gsap.getProperty(sgEl, "opacity") < 0.02) { gsap.set(sgEl, { opacity: 0, y: 0 }); old.replaceChildren(); sgEl.classList.remove("live"); return; }
      gsap.to(sgEl, { opacity: 0, y: 12, duration: 0.38, ease: "power2.in", onComplete: () => { old.replaceChildren(); sgEl.classList.remove("live"); } });
      return;
    }
    const list = document.createElement("div");
    list.className = "sg-list";
    list.innerHTML = phrases.map(p => `<span class="sg-p"><i>\u201C</i>${esc(p)}<i>\u201D</i></span>`).join("");
    const wasOn = sgEl.classList.contains("live") && +gsap.getProperty(sgEl, "opacity") > 0.02 && old.childElementCount > 0;
    const w0 = sgEl.offsetWidth;
    if (wasOn && !inst) {
      // crossfade: the old list lifts out of the flow and fades where it stood
      gsap.set(old, { position: "absolute", left: old.offsetLeft, top: old.offsetTop, width: old.offsetWidth, margin: 0 });
      sgEl.appendChild(list);
      gsap.to(old, { opacity: 0, y: -8, duration: 0.22, ease: "power2.in", onComplete: () => old.remove() });
      if (+gsap.getProperty(sgEl, "opacity") < 1) gsap.to(sgEl, { opacity: 1, y: 0, duration: 0.3, ease: "power2.out" });   // caught mid fade-out
      const w1 = sgEl.offsetWidth;
      if (Math.abs(w1 - w0) > 1) gsap.fromTo(sgEl, { width: w0 }, { width: w1, duration: 0.5, ease: "power3.inOut", clearProps: "width" });
    } else {
      old.remove();
      sgEl.appendChild(list);
    }
    sgEl.classList.add("live");
    const ps = list.querySelectorAll(".sg-p");
    if (inst) { gsap.set(sgEl, { opacity: 1, y: 0 }); gsap.set(ps, { opacity: 1, x: 0 }); return; }
    if (!wasOn) {
      gsap.fromTo(sgEl, { opacity: 0, y: 16 }, { opacity: 1, y: 0, duration: 0.6, ease: "back.out(1.4)" });
      gsap.delayedCall(0.3, () => flashSeam(sgEl));
    }
    // each phrase settles in: a short slide that overshoots a little, a brief warm glow
    gsap.fromTo(ps, { opacity: 0, x: -12, filter: "brightness(1.9)" },
      { opacity: 1, x: 0, filter: "brightness(1)", duration: 0.55, ease: "back.out(2.2)", stagger: 0.24, delay: wasOn ? 0.18 : 0.35, clearProps: "filter" });
  }
  // the visitor started speaking: the hints step back until the next list
  function dimSuggest() { if (sgShown.length) sgRow.classList.add("dim"); }

  // ---------------------------------------------------------------- host sigil
  // Long-press (1.2 s) on the small sigil in the top-right corner, or Escape twice within
  // a second: the host ends this audience.
  function bindHost(onReset) {
    const el = $("#host-sigil"), ring = $("#host-sigil .ring");
    let t = null;
    const cancel = () => { t?.kill(); t = null; gsap.to(ring, { strokeDashoffset: 100, duration: 0.25 }); el.classList.remove("arming"); };
    el.addEventListener("pointerdown", (e) => {
      e.preventDefault(); e.stopPropagation();
      el.classList.add("arming");
      t = gsap.fromTo(ring, { strokeDashoffset: 100 }, { strokeDashoffset: 0, duration: 1.2, ease: "none", onComplete: () => { cancel(); onReset(); } });
    });
    for (const ev of ["pointerup", "pointerleave", "pointercancel"]) el.addEventListener(ev, cancel);
    let lastEsc = 0;
    window.addEventListener("keydown", (e) => {
      if (e.key !== "Escape") return;
      const n = performance.now();
      if (n - lastEsc < 1000) { lastEsc = 0; onReset(); } else lastEsc = n;
    });
  }

  function reset() {
    addrTimer?.kill(); addrTimer = null;
    gsap.killTweensOf(addrEl); gsap.set(addrEl, { opacity: 0, x: 0, y: 0 }); addrEl.classList.remove("live");
    closeBargain(true);
    crownSeq++; verdictEl.classList.remove("live"); gsap.set(verdictEl, { opacity: 0, x: 0, y: 0 });
    clearUnmask();
    sgShown = []; sgRow.classList.remove("dim");
    gsap.killTweensOf([sgEl, ...sgEl.querySelectorAll(".sg-list, .sg-p")]);
    gsap.set(sgEl, { opacity: 0, x: 0, y: 0, clearProps: "width" }); sgEl.classList.remove("live");
    sgEl.querySelectorAll(".sg-list").forEach((l, i) => i ? l.remove() : (l.replaceChildren(), gsap.set(l, { clearProps: "all" })));
  }

  return { suggest, dimSuggest, get blocksSuggest() { return barg.classList.contains("live") || verdictEl.classList.contains("live") || um.classList.contains("live"); }, address, bargain, settleBargain, closeBargain, crown, uncrown, peel, unmask, clearUnmask, bindHost, reset, get bargainOpen() { return !!bargainState && bargainState.answered === null; } };
}
