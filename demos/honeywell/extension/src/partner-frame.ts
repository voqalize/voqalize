/**
 * The partner locator's frame (isolated world, every frame on
 * www.bullseyelocations.com/pages/*): Honeywell's "Find a partner" page holds
 * Bullseye's locator in a cross-origin iframe, so the page's own script cannot
 * reach in. This one runs inside it, and only when the frame sits on
 * buildings.honeywell.com.
 *
 * The page posts it a search (`partner.search`: country, place, radius); it
 * fills Bullseye's own form and presses Search, as a visitor would, and posts
 * back what the locator found (`partner.results`). Bullseye is an ASP.NET
 * form: choosing a country and searching each reload the frame, so the
 * search in progress is kept in the frame's sessionStorage and picked up
 * again on the next load.
 */

const PARENT = "https://buildings.honeywell.com";
const KEY = "voqalize.partner-search";
const COUNTRY = "ctl00_ContentPlaceHolder1_countryList";
const RADIUS = "ContentPlaceHolder1_radiusList";
const PLACE = "txtCityStateZip";
const SEARCH = "ContentPlaceHolder1_searchButton2";
const TOTAL = "ContentPlaceHolder1_lblTotal";
const MAX_PARTNERS = 5;

interface Job {
  id: string;
  place: string;
  country: string;
  radius?: number;
  /** Search has been pressed: the next load holds its answer. */
  searched?: boolean;
  /** Country has been chosen once: never loop on it. */
  countrySet?: boolean;
}

export interface Partner {
  name: string;
  address: string;
  distance: string;
  phone?: string;
  website?: string;
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
const clean = (s: string | null | undefined) => (s ?? "").replace(/\s+/g, " ").trim();

const inHoneywell = () => (location.ancestorOrigins?.[0] ?? "") === PARENT;

function post(msg: Record<string, unknown>): void {
  window.parent.postMessage({ voqalize: "partner", ...msg }, PARENT);
}

function save(job: Job | null): void {
  if (job) sessionStorage.setItem(KEY, JSON.stringify(job));
  else sessionStorage.removeItem(KEY);
}

function saved(): Job | null {
  try {
    return JSON.parse(sessionStorage.getItem(KEY) ?? "null") as Job | null;
  } catch {
    return null;
  }
}

const byId = <T extends HTMLElement>(id: string) => document.getElementById(id) as T | null;

function chooseOption(sel: HTMLSelectElement, want: string): boolean {
  const w = want.toLowerCase();
  const opt = [...sel.options].find((o) => clean(o.text).toLowerCase() === w || o.value.toLowerCase() === w)
    ?? [...sel.options].find((o) => clean(o.text).toLowerCase().startsWith(w));
  if (!opt) return false;
  if (sel.value === opt.value) return true;
  sel.value = opt.value;
  return true;
}

function partners(): Partner[] {
  return [...document.querySelectorAll<HTMLElement>(".itemWrap")].slice(0, MAX_PARTNERS).map((it) => {
    const q = (s: string) => clean(it.querySelector(s)?.textContent);
    const street = q("[itemprop=streetAddress]");
    const town = [q("[itemprop=addressLocality]"), [q("[itemprop=addressRegion]"), q("[itemprop=postalCode]")].filter(Boolean).join(" ")]
      .filter(Boolean)
      .join(", ");
    const phone = clean(it.querySelector("[itemprop=telephone]")?.getAttribute("data-content")) || undefined;
    const site = it.querySelector<HTMLAnchorElement>("a#website")?.href || undefined;
    return {
      name: q("h3[itemprop=name]") || q("h3"),
      address: [street, town].filter(Boolean).join(", "),
      distance: q(".resultsDist span"),
      ...(phone ? { phone } : {}),
      ...(site ? { website: site } : {}),
    };
  });
}

/** What the last search shows: its partners, or Bullseye's own complaint. */
function answer(): { total: number; partners: Partner[] } | { error: string } | null {
  const total = byId(TOTAL);
  if (total && clean(total.textContent)) return { total: Number(clean(total.textContent)) || 0, partners: partners() };
  const page = clean(document.body.innerText);
  if (/please enter a valid city/i.test(page)) return { error: "the locator did not recognise that place" };
  if (/no (results|distributors|locations) found|0 distributors/i.test(page)) return { total: 0, partners: [] };
  return null;
}

async function run(job: Job): Promise<void> {
  if (job.searched) {
    // The load after Search: report what it found.
    for (let i = 0; i < 20; i++) {
      const got = answer();
      if (got) {
        save(null);
        post({ kind: "results", id: job.id, place: job.place, ...got });
        return;
      }
      await sleep(250);
    }
    save(null);
    post({ kind: "results", id: job.id, place: job.place, error: "the locator gave no answer" });
    return;
  }
  const country = byId<HTMLSelectElement>(COUNTRY);
  const place = byId<HTMLInputElement>(PLACE);
  const search = byId<HTMLInputElement>(SEARCH);
  if (!place || !search) {
    save(null);
    post({ kind: "results", id: job.id, place: job.place, error: "the locator's search form is not there" });
    return;
  }
  // Some brands' locators have a country list; others take the place alone.
  if (country) {
    const before = country.value;
    if (!chooseOption(country, job.country)) {
      save(null);
      const countries = [...country.options].slice(1).map((o) => clean(o.text));
      post({ kind: "results", id: job.id, place: job.place, error: `the locator does not cover ${job.country}`, countries });
      return;
    }
    if (country.value !== before && !job.countrySet) {
      // Choosing a country posts the form back and reloads the frame.
      save({ ...job, countrySet: true });
      country.dispatchEvent(new Event("change", { bubbles: true }));
      return;
    }
  }
  if (job.radius) {
    const radius = byId<HTMLSelectElement>(RADIUS);
    if (radius) {
      const r = [...radius.options].map((o) => Number(o.value)).filter(Boolean).sort((a, b) => a - b);
      const fit = r.find((n) => n >= job.radius!) ?? r[r.length - 1];
      if (fit) radius.value = String(fit);
    }
  }
  // Typed as a visitor types it: Bullseye's watermark clears the box on focus.
  place.focus();
  await sleep(120);
  place.value = "";
  for (const ch of job.place) {
    place.value += ch;
    place.dispatchEvent(new Event("input", { bubbles: true }));
    await sleep(35);
  }
  place.dispatchEvent(new Event("change", { bubbles: true }));
  await sleep(250);
  save({ ...job, searched: true });
  search.click();
  // A form that never left (a validator said no) is answered here.
  await sleep(4000);
  const got = answer();
  if (saved()?.searched && got && "error" in got) {
    save(null);
    post({ kind: "results", id: job.id, place: job.place, ...got });
  }
}

if (inHoneywell()) {
  addEventListener("message", (e: MessageEvent) => {
    if (e.origin !== PARENT || e.source !== window.parent) return;
    const d = e.data as { voqalize?: string; kind?: string; id?: string; place?: string; country?: string; radius?: number };
    if (d?.voqalize !== "partner" || d.kind !== "search" || !d.id || !d.place) return;
    if (saved()?.id === d.id) return; // already on it
    post({ kind: "ack", id: d.id });
    const job: Job = { id: d.id, place: d.place, country: d.country || "United States", ...(d.radius ? { radius: d.radius } : {}) };
    save(job);
    void run(job);
  });
  const job = saved();
  if (job) void run(job);
  post({ kind: "ready" });
}
