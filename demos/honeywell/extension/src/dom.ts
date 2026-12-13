/**
 * Page helpers for the adapter: scrolling the window under Honeywell's fixed
 * header, waiting for the page, and matching what the brain named against
 * what the page shows. Every move between pages is a full load, so nothing
 * here survives a page.
 */

export const WAIT_MS = 8000;

export const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));
export const clean = (s: string | null | undefined) => (s ?? "").replace(/\s+/g, " ").trim();
/** For matching what the brain said against what the page shows: case,
 *  accents, curly quotes, dashes and closing punctuation folded. */
export const norm = (s: string | null | undefined) =>
  clean(s)
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[‘’]/g, "'")
    .replace(/[“”]/g, '"')
    .replace(/[‐-―]/g, "-")
    .replace(/\s*&\s*/g, " and ")
    .replace(/[.:?!\s]+$/, "")
    .trim();

export const visible = (el: Element | null | undefined): el is HTMLElement => {
  if (!el) return false;
  const r = el.getBoundingClientRect();
  return r.width > 0 && r.height > 0;
};

export async function waitFor<T>(fn: () => T | null | undefined | false, ms = WAIT_MS): Promise<T | null> {
  const until = Date.now() + ms;
  for (;;) {
    const v = fn();
    if (v) return v;
    if (Date.now() > until) return null;
    await sleep(100);
  }
}

/** The best of `options` for `want`: exact, then prefix either way, then
 *  contains — as the brain matches it. */
export function pick<T>(want: string, options: T[], label: (o: T) => string): T | null {
  const w = norm(want);
  if (!w) return null;
  const labelled = options.map((o) => [norm(label(o)), o] as const);
  for (const test of [
    (o: string) => o === w,
    (o: string) => o.startsWith(w),
    (o: string) => w.startsWith(o) && o.length > w.length / 2,
    (o: string) => o.includes(w),
  ]) {
    const hit = labelled.find(([o]) => o && test(o));
    if (hit) return hit[1];
  }
  return null;
}

// ─── Scrolling ────────────────────────────────────────────────────────────

/** The height of whatever is pinned to the top of the viewport: Honeywell's
 *  fixed header. */
export function headerHeight(): number {
  let h = 0;
  for (const el of document.querySelectorAll<HTMLElement>(
    "header.global-header, header.main, .sticky-top, .fixed-top, header",
  )) {
    if (el.closest("[data-voqalize]") || el.matches("#sticky-booking, .fixed-bottom")) continue;
    const style = getComputedStyle(el);
    if (style.position !== "fixed" && style.position !== "sticky") continue;
    const r = el.getBoundingClientRect();
    if (r.height > 0 && r.height < 240 && r.top <= 130) h = Math.max(h, r.bottom);
  }
  return h;
}

/** Scroll the window so `el` sits under the header (`top`) or in the middle. */
export async function scrollTo(el: Element, where: "top" | "center" = "center"): Promise<void> {
  for (let pass = 0; pass < 3; pass++) {
    const r = el.getBoundingClientRect();
    const head = headerHeight();
    const room = window.innerHeight - head;
    const want = where === "top" || r.height > room * 0.8 ? head + 16 : head + (room - r.height) / 2;
    const delta = r.top - want;
    if (Math.abs(delta) < 4) return;
    const from = window.scrollY;
    window.scrollBy({ top: delta, behavior: pass === 0 ? "smooth" : "auto" });
    // A page too short to bring it there never will: stop once the scroll
    // has stopped, not after 1.2 s a pass.
    let last = from;
    let still = 0;
    const there = await waitFor(() => {
      if (Math.abs(el.getBoundingClientRect().top - want) < 4) return true;
      still = window.scrollY === last ? still + 1 : 0;
      last = window.scrollY;
      return still >= 3;
    }, 1200);
    if (there && Math.abs(el.getBoundingClientRect().top - want) >= 4) return;
    // Lazy images above it may have loaded and pushed it down: go again.
  }
}

/** The page's own corner widgets and the cookie banner stand aside while the
 *  extension runs: they sit where Emily's widget does. */
export function styleThePage(): void {
  if (document.querySelector("style[data-voqalize=honeywell]")) return;
  const style = document.createElement("style");
  style.setAttribute("data-voqalize", "honeywell");
  style.textContent = `
    #onetrust-banner-sdk, #onetrust-consent-sdk, .onetrust-pc-dark-filter, #truste-consent-track,
    #consent_blackbar, .truste_overlay, .truste_box_overlay, #embeddedMessagingFrame,
    .embeddedServiceHelpButton, #drift-widget-container, #qualified-app { display: none !important; }
    .grecaptcha-badge { visibility: hidden !important; }
  `;
  (document.head ?? document.documentElement).appendChild(style);
}
