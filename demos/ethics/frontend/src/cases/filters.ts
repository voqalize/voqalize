/**
 * The console's pure logic: segment, filter, sort, KPIs and chart series over
 * `CaseRecord[]`. No React, no storage, no company data (a city resolver is
 * passed in), so `filters.test.ts` drives it directly.
 */
import type { CaseRecord, Kind, Priority, Status } from "../data/types";
import { categoryLabel, reporterLabel } from "./labels";

export type Segment = Kind | "all";
export type SortKey = "received" | "priority" | "status";
export type UnitKind =
  | "corporate"
  | "factory"
  | "warehouse"
  | "ecom"
  | "store"
  | "franchise"
  | "vendor"
  | "jobwork"
  | "logistics"
  | "contractor"
  | "agency";

export const UNIT_KIND_LABEL: Record<UnitKind, string> = {
  corporate: "Corporate office",
  factory: "Factories",
  warehouse: "Warehouse",
  ecom: "E-commerce",
  store: "Company stores",
  franchise: "Franchise stores",
  vendor: "Vendors",
  jobwork: "Job-work units",
  logistics: "Logistics partners",
  contractor: "Contractors",
  agency: "Manpower agencies",
};

const PREFIX_KIND: [string, UnitKind][] = [
  ["CORP", "corporate"],
  ["FAC", "factory"],
  ["WH", "warehouse"],
  ["ECOM", "ecom"],
  ["ST", "store"],
  ["FR", "franchise"],
  ["VN", "vendor"],
  ["JW", "jobwork"],
  ["LP", "logistics"],
  ["SC", "contractor"],
  ["MA", "agency"],
];

/** The business-unit kind of a unit code (`ST-BLR-07` → store), by its prefix. */
export function unitKindOf(code?: string): UnitKind | undefined {
  if (!code) return undefined;
  const head = code.split("-")[0].toUpperCase();
  return PREFIX_KIND.find(([p]) => p === head)?.[1];
}

export interface CaseFilters {
  segment: Segment;
  q: string;
  categories: string[];
  priorities: Priority[];
  statuses: Status[];
  unitKinds: UnitKind[];
  cities: string[];
  reporters: string[];
  anonymity: CaseRecord["reporter"]["anonymity"][];
  evidence: "any" | "yes" | "no";
  from?: string; // YYYY-MM-DD, inclusive (IST)
  to?: string; // YYYY-MM-DD, inclusive (IST)
  tags: string[];
  sort: SortKey;
  dir: "asc" | "desc";
}

export const EMPTY_FILTERS: CaseFilters = {
  segment: "ethics",
  q: "",
  categories: [],
  priorities: [],
  statuses: [],
  unitKinds: [],
  cities: [],
  reporters: [],
  anonymity: [],
  evidence: "any",
  tags: [],
  sort: "received",
  dir: "desc",
};

/** How many of the narrowing filters (not segment, search or sort) are set. */
export function activeFilterCount(f: CaseFilters): number {
  return (
    f.categories.length +
    f.priorities.length +
    f.statuses.length +
    f.unitKinds.length +
    f.cities.length +
    f.reporters.length +
    f.anonymity.length +
    f.tags.length +
    (f.evidence !== "any" ? 1 : 0) +
    (f.from ? 1 : 0) +
    (f.to ? 1 : 0)
  );
}

export const PRIORITY_RANK: Record<Priority, number> = { critical: 4, high: 3, medium: 2, low: 1 };
export const STATUS_RANK: Record<Status, number> = { new: 1, triaged: 2, investigating: 3, closed: 4 };

export const evidenceCount = (c: CaseRecord) => c.evidence?.length ?? 0;
export const hasEvidence = (c: CaseRecord) => evidenceCount(c) > 0 || !!c.evidence_described;

/** The IST calendar day of an ISO datetime, as YYYY-MM-DD. */
export function istDay(iso: string): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "";
  return new Date(t + 5.5 * 3600_000).toISOString().slice(0, 10);
}

export type CityOf = (c: CaseRecord) => string | undefined;
export const defaultCityOf: CityOf = (c) => c.location?.city;

function haystack(c: CaseRecord, cityOf: CityOf): string {
  return [
    c.ref,
    c.title,
    c.summary,
    c.unit_code,
    cityOf(c),
    c.location?.note,
    categoryLabel(c.category),
    c.service?.order_ref,
    c.service?.need,
    c.hr?.topic,
    ...(c.tags ?? []),
    c.reporter.anonymity === "anonymous" ? "anonymous" : reporterLabel(c.reporter.relationship),
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();
}

/** Every filter except the segment. Used for the segment counts too. */
export function matchesFilters(c: CaseRecord, f: CaseFilters, cityOf: CityOf = defaultCityOf): boolean {
  if (f.categories.length && !(c.category && f.categories.includes(c.category))) return false;
  if (f.priorities.length && !(c.priority && f.priorities.includes(c.priority))) return false;
  if (f.statuses.length && !f.statuses.includes(c.status)) return false;
  if (f.unitKinds.length) {
    const k = unitKindOf(c.unit_code);
    if (!k || !f.unitKinds.includes(k)) return false;
  }
  if (f.cities.length) {
    const city = cityOf(c);
    if (!city || !f.cities.includes(city)) return false;
  }
  if (f.reporters.length && !f.reporters.includes(c.reporter.relationship)) return false;
  if (f.anonymity.length && !f.anonymity.includes(c.reporter.anonymity)) return false;
  if (f.evidence === "yes" && !hasEvidence(c)) return false;
  if (f.evidence === "no" && hasEvidence(c)) return false;
  if (f.from || f.to) {
    const d = istDay(c.received);
    if (f.from && d < f.from) return false;
    if (f.to && d > f.to) return false;
  }
  if (f.tags.length && !f.tags.every((t) => c.tags?.includes(t))) return false;
  const q = f.q.trim().toLowerCase();
  if (q) {
    const hay = haystack(c, cityOf);
    if (!q.split(/\s+/).every((w) => hay.includes(w))) return false;
  }
  return true;
}

export function sortCases(list: CaseRecord[], key: SortKey, dir: "asc" | "desc"): CaseRecord[] {
  const s = dir === "asc" ? 1 : -1;
  const byTime = (a: CaseRecord, b: CaseRecord) => Date.parse(a.received) - Date.parse(b.received);
  return [...list].sort((a, b) => {
    let d = 0;
    if (key === "priority") d = (a.priority ? PRIORITY_RANK[a.priority] : 0) - (b.priority ? PRIORITY_RANK[b.priority] : 0);
    else if (key === "status") d = STATUS_RANK[a.status] - STATUS_RANK[b.status];
    // Ties fall back to newest first, whatever the direction.
    return d !== 0 ? d * s : key === "received" ? byTime(a, b) * s : -byTime(a, b);
  });
}

export function applyFilters(list: CaseRecord[], f: CaseFilters, cityOf: CityOf = defaultCityOf): CaseRecord[] {
  const kept = list.filter((c) => (f.segment === "all" || c.kind === f.segment) && matchesFilters(c, f, cityOf));
  return sortCases(kept, f.sort, f.dir);
}

/** Records per segment under the current filters (so the tabs say what each holds). */
export function segmentCounts(list: CaseRecord[], f: CaseFilters, cityOf: CityOf = defaultCityOf): Record<Segment, number> {
  const out: Record<Segment, number> = { ethics: 0, service: 0, hr: 0, all: 0 };
  for (const c of list) {
    if (!matchesFilters(c, f, cityOf)) continue;
    out[c.kind] += 1;
    out.all += 1;
  }
  return out;
}

export function median(xs: number[]): number {
  if (!xs.length) return 0;
  const s = [...xs].sort((a, b) => a - b);
  const m = Math.floor(s.length / 2);
  return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
}

export interface Kpis {
  contacts: number;
  contactsPrev: number;
  ethics: number;
  ethicsShare: number;
  service: number;
  serviceShare: number;
  hr: number;
  hrShare: number;
  criticalOpen: number;
  highOpen: number;
  medianIntakeS: number;
  medianEthicsIntakeS: number;
  openEthics: number;
}

const DAY = 86_400_000;

/** Last-30-days figures (and the 30 before, for contacts), open counts over all time. */
export function computeKpis(list: CaseRecord[], now: number = Date.now()): Kpis {
  const t = (c: CaseRecord) => Date.parse(c.received);
  const win = list.filter((c) => t(c) > now - 30 * DAY && t(c) <= now + DAY);
  const prev = list.filter((c) => t(c) > now - 60 * DAY && t(c) <= now - 30 * DAY);
  const n = (k: Kind) => win.filter((c) => c.kind === k).length;
  const share = (x: number) => (win.length ? Math.round((x / win.length) * 100) : 0);
  const open = list.filter((c) => c.kind === "ethics" && c.status !== "closed");
  return {
    contacts: win.length,
    contactsPrev: prev.length,
    ethics: n("ethics"),
    ethicsShare: share(n("ethics")),
    service: n("service"),
    serviceShare: share(n("service")),
    hr: n("hr"),
    hrShare: share(n("hr")),
    criticalOpen: open.filter((c) => c.priority === "critical").length,
    highOpen: open.filter((c) => c.priority === "high").length,
    medianIntakeS: median(win.map((c) => c.intake.duration_s).filter((x) => x > 0)),
    medianEthicsIntakeS: median(win.filter((c) => c.kind === "ethics").map((c) => c.intake.duration_s).filter((x) => x > 0)),
    openEthics: open.length,
  };
}

/** Ethics records per category, largest first (categories with none are left out). */
export function byCategory(list: CaseRecord[]): { id: string; n: number }[] {
  const m = new Map<string, number>();
  for (const c of list) if (c.kind === "ethics" && c.category) m.set(c.category, (m.get(c.category) ?? 0) + 1);
  return [...m.entries()].map(([id, n]) => ({ id, n })).sort((a, b) => b.n - a.n || a.id.localeCompare(b.id));
}

export interface WeekBucket {
  start: number; // ms, IST midnight of the week's Monday
  ethics: number;
  service: number;
  hr: number;
}

/** Contacts per ISO week (Monday start, IST) for the last `weeks` weeks, oldest first. */
export function byWeek(list: CaseRecord[], weeks: number, now: number = Date.now()): WeekBucket[] {
  const IST = 5.5 * 3600_000;
  const local = new Date(now + IST);
  const dow = (local.getUTCDay() + 6) % 7; // Monday = 0
  const thisMonday = Date.UTC(local.getUTCFullYear(), local.getUTCMonth(), local.getUTCDate()) - dow * DAY - IST;
  const out: WeekBucket[] = [];
  for (let i = weeks - 1; i >= 0; i--) out.push({ start: thisMonday - i * 7 * DAY, ethics: 0, service: 0, hr: 0 });
  for (const c of list) {
    const t = Date.parse(c.received);
    const idx = Math.floor((t - out[0].start) / (7 * DAY));
    if (idx >= 0 && idx < out.length) out[idx][c.kind] += 1;
  }
  return out;
}

/** Every tag in use, most used first. */
export function allTags(list: CaseRecord[]): string[] {
  const m = new Map<string, number>();
  for (const c of list) for (const t of c.tags ?? []) m.set(t, (m.get(t) ?? 0) + 1);
  return [...m.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([t]) => t);
}

/** The highest number used by a prefix (`SPK-24007` → 24007), across refs. */
export function highestNumber(refs: string[], prefix: string): number {
  let hi = 0;
  for (const r of refs) {
    if (!r.startsWith(prefix)) continue;
    const n = Number.parseInt(r.slice(prefix.length), 10);
    if (Number.isFinite(n) && n > hi) hi = n;
  }
  return hi;
}

export const REF_PREFIX: Record<Kind, string> = { ethics: "SPK-", service: "CC-", hr: "HRG-" };
/** Default first numbers when nothing is seeded (CONTRACT: SPK-24nnn, CC-61nnn, HRG-13nnn). */
export const REF_BASE: Record<Kind, number> = { ethics: 24000, service: 61000, hr: 13000 };

export function nextRefFrom(refs: string[], kind: Kind): string {
  const p = REF_PREFIX[kind];
  return `${p}${Math.max(highestNumber(refs, p), REF_BASE[kind]) + 1}`;
}

/** Merge seeds with filed records (a filed ref replaces a seed of the same ref), newest first. */
export function mergeCases(seeds: CaseRecord[], filed: CaseRecord[]): CaseRecord[] {
  const m = new Map<string, CaseRecord>();
  for (const c of seeds) m.set(c.ref, c);
  for (const c of filed) m.set(c.ref, { ...c, filed_here: true });
  return [...m.values()].sort((a, b) => Date.parse(b.received) - Date.parse(a.received));
}
