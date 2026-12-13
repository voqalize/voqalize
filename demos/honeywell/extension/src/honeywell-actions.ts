/**
 * The buildings.honeywell.com adapter: drive Honeywell's AEM site from the
 * outside, with no help from Honeywell's developers.
 *
 * It registers Emily's moves with Stage: her cue `core.show` (scroll to a
 * heading, or to words on the page, and ring it), `honeywell.navigate` (a
 * full page load: the site has no client-side router) and
 * `honeywell.play_video`. `report` says what the page is (`page_changed`:
 * its headings and its videos) once the call is up on it and whenever the
 * tab comes back to the front; `start` reports it again as late parts render.
 *
 * Videos on the site are Vidyard's, in two shapes: an inline player
 * (`img.vidyard-player-embed[data-uuid]`, which Vidyard's script turns into
 * an iframe) and a "watch" link to share.vidyard.com that opens a new tab. A
 * few pages embed YouTube. An inline player is played where it is, through
 * Vidyard's own page API (this script runs in the page's world); anything
 * else, and any video the brain names by its Vidyard id, plays in an overlay
 * on the page in front, so the visitor never leaves the call's tab.
 */

import { domSettled, type MoveContext } from "@voqalize/stage";
import type { Adapter } from "@voqalize/stage/extension";

import { clean, norm, pick, sleep, styleThePage } from "./dom";
import { scene } from "./scene.gen";
import { asStage, attributeTo, type FindPartnerArgs, MOVE, type NavigateArgs, type PlayVideoArgs, SITE } from "./site";

const MAX_HEADINGS = 60;
const SKIP = "header, footer, nav, .global-header, .global-footer, script, style, noscript, [data-voqalize], [aria-hidden=true]";

const root = (): HTMLElement => document.querySelector<HTMLElement>("main") ?? document.body;

const laidOut = (el: Element) =>
  !!((el as HTMLElement).offsetWidth || (el as HTMLElement).offsetHeight || el.getClientRects().length);

const text = (el: Element | null | undefined) => clean((el as HTMLElement | null)?.innerText || el?.textContent).slice(0, 160);

// ─── What the page shows ──────────────────────────────────────────────────

function headingEls(): HTMLElement[] {
  const seen = new Set<string>();
  const out: HTMLElement[] = [];
  // A product page's detail sits behind Bootstrap tabs (Overview,
  // Specifications, Resources, SKUs): each tab counts as a heading, and
  // showing one opens it.
  for (const h of root().querySelectorAll<HTMLElement>("h1, h2, h3, h4, [role=tab][data-toggle=tab], [role=tab][data-bs-toggle=tab]")) {
    if (h.closest(SKIP) || !laidOut(h)) continue;
    const t = text(h);
    if (!t || t.length < 3 || seen.has(norm(t))) continue;
    seen.add(norm(t));
    out.push(h);
  }
  return out;
}

interface Video {
  title: string;
  /** What to ring and scroll to. */
  el: HTMLElement;
  kind: "vidyard-inline" | "vidyard-link" | "youtube";
  id: string;
}

const VIDYARD_LINK = /(?:share|video)\.vidyard\.com\/watch\/([A-Za-z0-9_-]+)/;
const YOUTUBE = /(?:youtube\.com\/(?:embed\/|watch\?v=)|youtu\.be\/)([A-Za-z0-9_-]{6,})/;

/** The title a video's own block gives it: the carousel slide's subtitle, the
 *  nearest heading before it, or its own alt text. */
function titleFor(el: Element): string {
  const block = el.closest(".slide, .slide__container, .cmp-teaser, .card, section, .aem-GridColumn");
  const sub = block?.querySelector(".slide__subtitle, h2, h3, h4");
  if (sub && text(sub)) return text(sub);
  const own = el.getAttribute("title") || el.getAttribute("alt") || el.getAttribute("data-title");
  if (own && clean(own)) return clean(own);
  return "";
}

function videos(): Video[] {
  const out: Video[] = [];
  const seen = new Set<string>();
  const add = (v: Video) => {
    if (seen.has(v.id)) return;
    seen.add(v.id);
    out.push(v);
  };
  const r = root();
  // Inline Vidyard players: the placeholder image, or the iframe it became.
  for (const el of r.querySelectorAll<HTMLElement>("img.vidyard-player-embed[data-uuid], [data-uuid].vidyard-player-embed")) {
    if (el.closest(SKIP)) continue;
    const id = el.dataset.uuid!;
    const shown = el.closest<HTMLElement>(".vidyard-player-container") ?? el.parentElement ?? el;
    add({ title: titleFor(el), el: laidOut(el) ? el : shown, kind: "vidyard-inline", id });
  }
  for (const f of r.querySelectorAll<HTMLIFrameElement>("iframe[src*='play.vidyard.com']")) {
    const id = /play\.vidyard\.com\/(?:embed\/v4\/)?([A-Za-z0-9_-]{10,})/.exec(f.src)?.[1];
    if (id) add({ title: titleFor(f), el: f, kind: "vidyard-inline", id });
  }
  for (const a of r.querySelectorAll<HTMLAnchorElement>("a[href*='vidyard.com/watch/']")) {
    if (a.closest(SKIP) || !laidOut(a)) continue;
    const id = VIDYARD_LINK.exec(a.href)?.[1];
    if (id) add({ title: titleFor(a) || text(a), el: a, kind: "vidyard-link", id });
  }
  for (const f of r.querySelectorAll<HTMLIFrameElement>("iframe[src*='youtube.com/embed/'], iframe[data-src*='youtube.com/embed/']")) {
    const id = YOUTUBE.exec(f.src || f.dataset.src || "")?.[1];
    if (id) add({ title: titleFor(f) || f.title, el: f, kind: "youtube", id });
  }
  for (const a of r.querySelectorAll<HTMLAnchorElement>("a[href*='youtube.com/watch'], a[href*='youtu.be/']")) {
    if (a.closest(SKIP) || !laidOut(a)) continue;
    const id = YOUTUBE.exec(a.href)?.[1];
    if (id) add({ title: titleFor(a) || text(a), el: a, kind: "youtube", id });
  }
  return out.map((v, i) => ({ ...v, title: v.title || `Video ${i + 1}` }));
}

interface PageReport {
  url: string;
  path: string;
  title: string;
  headings: string[];
  videos: string[];
}

function context(): PageReport {
  return {
    url: location.href,
    path: location.pathname,
    title: clean(document.title.replace(/\s*\|\s*Honeywell.*$/i, "")),
    headings: headingEls().map(text).slice(0, MAX_HEADINGS),
    // "title [id]": the brain knows each id's real title, length and transcript.
    videos: videos().map((v) => `${v.title} [${v.id}]`),
  };
}

// ─── show ─────────────────────────────────────────────────────────────────

/** The smallest element on the page whose own text holds `words`. */
function findWords(words: string): HTMLElement | null {
  const w = norm(words);
  if (!w) return null;
  let best: HTMLElement | null = null;
  let bestLen = Infinity;
  for (const el of root().querySelectorAll<HTMLElement>("h1,h2,h3,h4,h5,h6,p,li,a,span,strong,td,th,dt,dd,figcaption,button")) {
    if (el.closest(SKIP) || !laidOut(el)) continue;
    const t = norm(el.innerText || el.textContent);
    if (!t.includes(w)) continue;
    if (t.length < bestLen) {
      best = el;
      bestLen = t.length;
    }
  }
  return best;
}

async function show(target: string, c: MoveContext): Promise<string> {
  const heads = headingEls();
  const h = pick(target, heads, text) ?? findWords(target);
  if (!h) return c.refuse("target", `no heading or words "${target}" on ${location.pathname}`, heads.map(text).slice(0, 25));
  if (h.matches("[role=tab]")) {
    // Open the tab, then point at what it holds.
    h.click();
    await sleep(350);
    const pane = document.getElementById(h.getAttribute("aria-controls") ?? "");
    await c.scrollTo(h);
    await c.ring(pane && laidOut(pane) ? h.closest<HTMLElement>("ul, .nav") ?? h : h);
    return `opened the "${text(h)}" tab`;
  }
  await c.reveal(h);
  await c.scrollTo(h);
  const block = h.matches("h1,h2,h3,h4") ? h : (h.closest<HTMLElement>("p, li, td, .slide__text") ?? h);
  await c.ring(block);
  return `showing "${text(h).slice(0, 80)}"`;
}

// ─── navigate ─────────────────────────────────────────────────────────────

const pathOf = (u: string | URL) => new URL(u, SITE).pathname.replace(/\/+$/, "").toLowerCase();

async function navigate(args: NavigateArgs, c: MoveContext): Promise<string> {
  if (typeof args.path !== "string" || !args.path) return c.refuse("path", `not a path: ${String(args.path)}`);
  let target: URL;
  try {
    target = new URL(args.path, SITE);
  } catch {
    return c.refuse("path", `not a path: ${args.path}`);
  }
  if (target.host !== "buildings.honeywell.com") return c.refuse("path", `${target.href} is not on buildings.honeywell.com`);
  if (pathOf(target) === pathOf(location.href)) {
    window.scrollTo({ top: 0, behavior: "smooth" });
    emitter?.("page_changed", context());
    return `already on ${location.pathname}`;
  }
  // A link to it on screen is rung first, as a person would point at it.
  const link = [...document.querySelectorAll<HTMLAnchorElement>("a[href]")].find((a) => {
    try {
      return pathOf(a.href) === pathOf(target) && a.getBoundingClientRect().top >= 0 && a.getBoundingClientRect().bottom <= innerHeight && laidOut(a);
    } catch {
      return false;
    }
  });
  if (link) await c.ring(link);
  if (!c.loadThen) throw new Error("this page cannot load another and finish the move there");
  return c.loadThen(target.href);
}

// ─── play_video ───────────────────────────────────────────────────────────

interface VidyardPlayer {
  play(): void;
  pause(): void;
  seek(seconds: number): void;
  ready(): Promise<void>;
}
declare global {
  interface Window {
    VidyardV4?: { api: { getPlayersByUUID(uuid: string): VidyardPlayer[] } };
  }
}

const IS_VIDYARD_ID = /^[A-Za-z0-9_-]{18,26}$/;
const IS_YOUTUBE_ID = /^[A-Za-z0-9_-]{11}$/;

function closeOverlay(): void {
  document.querySelector("[data-voqalize=honeywell-video]")?.remove();
}

/** Play a video in an overlay on the page in front. */
async function overlay(kind: "vidyard" | "youtube", id: string, start: number, title: string, c: MoveContext): Promise<string> {
  closeOverlay();
  const wrap = document.createElement("div");
  wrap.setAttribute("data-voqalize", "honeywell-video");
  wrap.style.cssText =
    "position:fixed;inset:0;z-index:2147482000;background:rgba(0,0,0,.72);display:grid;place-items:center;";
  const box = document.createElement("div");
  box.style.cssText = "position:relative;width:min(1100px,86vw);aspect-ratio:16/9;background:#000;box-shadow:0 20px 60px rgba(0,0,0,.5);";
  const frame = document.createElement("iframe");
  frame.allow = "autoplay; fullscreen; picture-in-picture";
  frame.allowFullscreen = true;
  frame.style.cssText = "width:100%;height:100%;border:0;display:block;";
  frame.src =
    kind === "vidyard"
      ? `https://play.vidyard.com/${id}.html?v=4&type=inline&autoplay=1${start ? `&second=${start}` : ""}`
      : `https://www.youtube.com/embed/${id}?autoplay=1&rel=0${start ? `&start=${start}` : ""}`;
  const close = document.createElement("button");
  close.textContent = "✕";
  close.setAttribute("aria-label", "Close the video");
  close.style.cssText =
    "position:absolute;top:-44px;right:0;width:36px;height:36px;border:0;border-radius:50%;background:#fff;color:#1a1a1a;font:600 16px Arial;cursor:pointer;";
  close.onclick = closeOverlay;
  wrap.onclick = (e) => {
    if (e.target === wrap) closeOverlay();
  };
  box.append(frame, close);
  wrap.append(box);
  document.body.append(wrap);
  await c.ring(box);
  return `playing "${title}" in a player over the page${start ? ` from ${start}s` : ""}`;
}

async function playVideo(args: PlayVideoArgs, c: MoveContext): Promise<string> {
  const start = Math.max(0, Math.floor(Number(args.start ?? 0)) || 0);
  const want = clean(String(args.video ?? ""));
  const all = videos();
  let v: Video | null = null;
  if (!want) v = all[0] ?? null;
  else if (/^\d{1,2}$/.test(want)) v = all[Number(want) - 1] ?? null;
  else v = all.find((x) => x.id === want) ?? pick(want, all, (x) => x.title);
  if (!v) {
    // Not on this page: a Vidyard or YouTube id from the brain's index plays over it.
    if (IS_VIDYARD_ID.test(want)) return overlay("vidyard", want, start, want, c);
    if (IS_YOUTUBE_ID.test(want)) return overlay("youtube", want, start, want, c);
    return c.refuse("video", `no video "${want}" on ${location.pathname}`, all.map((x) => x.title));
  }
  if (v.kind === "vidyard-inline") {
    await c.reveal(v.el);
    await c.scrollTo(v.el);
    await c.ring(v.el);
    const player = window.VidyardV4?.api.getPlayersByUUID(v.id)?.[0];
    if (player) {
      try {
        await Promise.race([player.ready(), sleep(3000)]);
        if (start) player.seek(start);
        player.play();
        return `playing "${v.title}" on the page${start ? ` from ${start}s` : ""}`;
      } catch {
        /* Vidyard's API refused: the overlay plays it instead. */
      }
    }
    return overlay("vidyard", v.id, start, v.title, c);
  }
  await c.scrollTo(v.el);
  await c.ring(v.el);
  return overlay(v.kind === "youtube" ? "youtube" : "vidyard", v.id, start, v.title, c);
}

// ─── find_partner ─────────────────────────────────────────────────────────

const PARTNER_PATH = "/us/en/support/find-partner";
const LOCATOR = "https://www.bullseyelocations.com";
const PARTNER_WAIT_MS = 25_000;

interface PartnerRow {
  name: string;
  address: string;
  distance: string;
  phone?: string;
  website?: string;
}
type PartnerAnswer = { kind: "results"; id: string; place: string; total?: number; partners?: PartnerRow[]; error?: string; countries?: string[] };

const optionsOf = (sel: HTMLSelectElement) =>
  [...sel.options].filter((o) => o.value && o.value !== "-1").map((o) => clean(o.text));

/** Choose `want` in a select as a visitor would, or say what it offers. */
async function choose(sel: HTMLSelectElement, want: string, arg: string, c: MoveContext): Promise<string> {
  const opts = [...sel.options].filter((o) => o.value && o.value !== "-1");
  // "Fire-Lite" is "Firelite" on this page: letters and digits alone decide a tie.
  const squash = (t: string) => norm(t).replace(/[^a-z0-9]/g, "");
  const w = squash(want);
  const hit =
    pick(want, opts, (o) => o.text) ??
    opts.find((o) => squash(o.text) === w) ??
    opts.find((o) => w.length > 2 && (squash(o.text).includes(w) || w.includes(squash(o.text))));
  if (!hit) return c.refuse(arg, `no ${arg} "${want}" on the partner page`, optionsOf(sel));
  await c.ring(sel);
  sel.value = hit.value;
  sel.dispatchEvent(new Event("change", { bubbles: true }));
  return clean(hit.text);
}

/** Ask the locator's frame to search, and wait for what it found. The frame
 *  may still be loading, or reload under a brand change: the ask is repeated
 *  until it is acknowledged. */
function searchLocator(frame: HTMLIFrameElement, ask: { place: string; country?: string; radius?: number }, c: MoveContext): Promise<PartnerAnswer> {
  const id = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
  return new Promise((resolve, reject) => {
    let acked = false;
    const send = () => frame.contentWindow?.postMessage({ voqalize: "partner", kind: "search", id, ...ask }, LOCATOR);
    const onMessage = (e: MessageEvent) => {
      if (e.origin !== LOCATOR) return;
      const d = e.data as { voqalize?: string; kind?: string; id?: string };
      if (d?.voqalize !== "partner") return;
      if (d.kind === "ready" && !acked) send();
      if (d.kind === "ack" && d.id === id) {
        acked = true;
        c.progress("waiting_site");
      }
      if (d.kind === "results" && d.id === id) {
        finish();
        resolve(d as PartnerAnswer);
      }
    };
    const retry = setInterval(() => {
      if (!acked) send();
    }, 700);
    const timer = setTimeout(() => {
      finish();
      reject(new Error("the partner locator did not answer"));
    }, PARTNER_WAIT_MS);
    const finish = () => {
      clearInterval(retry);
      clearTimeout(timer);
      removeEventListener("message", onMessage);
    };
    addEventListener("message", onMessage);
    send();
  });
}

function describePartner(p: PartnerRow, i: number): string {
  const bits = [p.address, p.distance && `${p.distance} away`, p.phone && `phone ${p.phone}`, p.website && `web ${p.website.replace(/^https?:\/\//, "").replace(/\/$/, "")}`];
  return `${i + 1}. ${p.name} (${bits.filter(Boolean).join("; ")})`;
}

async function findPartner(args: FindPartnerArgs, c: MoveContext): Promise<string> {
  const place = clean(String(args.place ?? ""));
  if (!place) return c.refuse("place", "no place to search near");
  if (pathOf(location.href) !== pathOf(PARTNER_PATH)) {
    if (!c.loadThen) throw new Error("this page cannot load another and finish the move there");
    return c.loadThen(new URL(PARTNER_PATH, SITE).href, { move: MOVE.findPartner, args });
  }
  const areaSel = document.getElementById("prodOptions") as HTMLSelectElement | null;
  const brandSel = document.getElementById("brandOptions") as HTMLSelectElement | null;
  if (!areaSel || !brandSel) throw new Error("the partner page's filters are not there");
  await c.scrollTo(areaSel);
  const area = await choose(areaSel, String(args.area ?? ""), "area", c);
  // The brand list fills in for the area.
  for (let i = 0; i < 20 && optionsOf(brandSel).length === 0; i++) await sleep(150);
  await sleep(300);
  const brands = optionsOf(brandSel);
  let brand: string;
  if (args.brand) brand = await choose(brandSel, String(args.brand), "brand", c);
  else if (brands.length === 1) brand = await choose(brandSel, brands[0]!, "brand", c);
  else return c.refuse("brand", `${area} needs a brand`, brands);
  // Choosing the brand loads that brand's locator in the frame.
  let frame: HTMLIFrameElement | null = null;
  for (let i = 0; i < 40; i++) {
    frame = document.getElementById("bullseye_iframe") as HTMLIFrameElement | null;
    if (frame?.src.startsWith(LOCATOR)) break;
    await sleep(150);
  }
  if (!frame?.src.startsWith(LOCATOR)) throw new Error("the partner locator did not load");
  await c.scrollTo(frame);
  const got = await searchLocator(
    frame,
    { place, ...(args.country ? { country: String(args.country) } : {}), ...(args.radius ? { radius: Number(args.radius) } : {}) },
    c,
  );
  await c.scrollTo(frame);
  await c.ring(frame);
  const what = `${brand} partners for ${area} near ${place}`;
  if (got.error) {
    return c.refuse("place", `${what}: ${got.error}`, got.countries ?? []);
  }
  if (!got.partners?.length) return `no ${what} on the locator; widen the radius or try a nearby city`;
  const shown = got.partners.map(describePartner).join(" ");
  const more = (got.total ?? 0) > got.partners.length ? ` (${got.total} in all; the nearest are listed)` : "";
  return `found ${what}${more}: ${shown}`;
}

// ─── Reporting ────────────────────────────────────────────────────────────

let emitter: ((event: string, payload: unknown) => void) | null = null;

function report(raw: (event: string, payload: unknown) => void): void {
  const emit = asStage(raw);
  emitter = emit;
  emit("page_changed", context());
}

/** Every page is a fresh load; it is reported again if its headings or
 *  videos grow as late parts render. */
function start(raw: (event: string, payload: unknown) => void): () => void {
  const emit = asStage(raw);
  emitter = emit;
  let last = context();
  let timer: ReturnType<typeof setTimeout> | null = null;
  const obs = new MutationObserver(() => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => {
      const now = context();
      if (now.headings.length !== last.headings.length || now.videos.length !== last.videos.length) {
        last = now;
        emit("page_changed", now);
      }
    }, 1200);
  });
  obs.observe(root(), { childList: true, subtree: true });
  const stopWatching = setTimeout(() => obs.disconnect(), 20_000);
  const onKey = (e: KeyboardEvent) => {
    if (e.key === "Escape") closeOverlay();
  };
  addEventListener("keydown", onKey);
  return () => {
    emitter = null;
    obs.disconnect();
    clearTimeout(stopWatching);
    if (timer) clearTimeout(timer);
    removeEventListener("keydown", onKey);
  };
}

export const honeywellAdapter: Adapter = (moves, kit) => {
  attributeTo(kit);
  styleThePage();
  scene.registerAll(moves, {
    [MOVE.show]: (a, c) => show(a.target, c),
    [MOVE.navigate]: (a, c) => navigate(a, c),
    [MOVE.playVideo]: (a, c) => playVideo(a, c),
    [MOVE.findPartner]: (a, c) => findPartner(a, c),
  });
  return {
    context: () => ({ ...context() }),
    report,
    start,
    ready: () => domSettled(),
  };
};

/** For checks run against the live site; the adapter is the only caller in the extension. */
export { context, show, videos };
