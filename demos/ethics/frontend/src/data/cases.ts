/**
 * The 40 seeded past contacts (CONTRACT.md, "Dates in seeds"). Seeds carry no
 * absolute dates: `received` is `{days_ago, time}` and any string may hold
 * `{{d-N}}` (N days before today, "14 Nov 2026") or `{{m-N}}` (N months back,
 * "November 2026"). They are rendered against today in Asia/Kolkata, so the
 * console always looks current. `when.start` / `when.end` that are a bare token
 * become ISO dates ("2026-11-14", or "2026-11" for a month).
 */
import raw from "../../../data/cases.json";
import type { CaseRecord } from "./types";

const TZ = "Asia/Kolkata";
const MONTHS_SHORT = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const MONTHS_LONG = [
  "January", "February", "March", "April", "May", "June",
  "July", "August", "September", "October", "November", "December",
];

/** A calendar day, kept in UTC fields so arithmetic never crosses a DST or offset. */
interface Day { y: number; m: number; d: number } // m is 0-based

function istDay(now: Date): Day {
  const parts = new Intl.DateTimeFormat("en-GB", {
    timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit",
  }).formatToParts(now);
  const get = (t: string) => Number(parts.find((p) => p.type === t)?.value);
  return { y: get("year"), m: get("month") - 1, d: get("day") };
}

function daysBefore(today: Day, n: number): Day {
  const t = new Date(Date.UTC(today.y, today.m, today.d - n));
  return { y: t.getUTCFullYear(), m: t.getUTCMonth(), d: t.getUTCDate() };
}

function monthsBefore(today: Day, n: number): { y: number; m: number } {
  const t = new Date(Date.UTC(today.y, today.m - n, 1));
  return { y: t.getUTCFullYear(), m: t.getUTCMonth() };
}

const pad = (n: number) => String(n).padStart(2, "0");
const isoDay = (d: Day) => `${d.y}-${pad(d.m + 1)}-${pad(d.d)}`;
const showDay = (d: Day) => `${pad(d.d)} ${MONTHS_SHORT[d.m]} ${d.y}`;

const TOKEN = /\{\{\s*([dm])-(\d+)\s*\}\}/g;
const BARE_TOKEN = /^\{\{\s*([dm])-(\d+)\s*\}\}$/;

/** Replace `{{d-N}}` / `{{m-N}}` in a display string. */
export function renderTokens(s: string, today: Date = new Date()): string {
  const t = istDay(today);
  return s.replace(TOKEN, (_all, k: string, n: string) => {
    if (k === "d") return showDay(daysBefore(t, Number(n)));
    const mo = monthsBefore(t, Number(n));
    return `${MONTHS_LONG[mo.m]} ${mo.y}`;
  });
}

/** A bare token as an ISO date ("2026-11-14" or "2026-11"); any other string as-is. */
function tokenToIso(s: string, t: Day): string {
  const m = BARE_TOKEN.exec(s.trim());
  if (!m) return s;
  if (m[1] === "d") return isoDay(daysBefore(t, Number(m[2])));
  const mo = monthsBefore(t, Number(m[2]));
  return `${mo.y}-${pad(mo.m + 1)}`;
}

function renderDeep(v: unknown, t: Date, day: Day, key?: string): unknown {
  if (typeof v === "string") {
    if ((key === "start" || key === "end") && BARE_TOKEN.test(v.trim())) return tokenToIso(v, day);
    return renderTokens(v, t);
  }
  if (Array.isArray(v)) return v.map((x) => renderDeep(x, t, day));
  if (v && typeof v === "object") {
    const out: Record<string, unknown> = {};
    for (const [k, x] of Object.entries(v)) out[k] = renderDeep(x, t, day, k);
    return out;
  }
  return v;
}

interface SeedReceived { days_ago: number; time: string }
type Seed = Omit<CaseRecord, "received" | "intake"> & {
  received: SeedReceived;
  intake: Omit<CaseRecord["intake"], "started"> & { started?: string };
};

export const SEEDS: readonly Seed[] = (raw as unknown as { cases: Seed[] }).cases;

function receivedIso(r: SeedReceived, t: Day): string {
  const [hh = "10", mm = "00"] = r.time.split(":");
  return `${isoDay(daysBefore(t, r.days_ago))}T${pad(Number(hh))}:${pad(Number(mm))}:00+05:30`;
}

/** ISO datetime in IST, `seconds` before the given IST ISO datetime. */
function minusSeconds(iso: string, seconds: number): string {
  const ms = Date.parse(iso) - seconds * 1000 + 5.5 * 3600 * 1000; // shift to IST wall clock
  const d = new Date(ms);
  return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}T${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}+05:30`;
}

/** The seeds rendered against `today` (IST), newest first. */
export function seedCases(today: Date = new Date()): CaseRecord[] {
  const day = istDay(today);
  const out = SEEDS.map((s) => {
    const { received, intake, ...rest } = s;
    const rendered = renderDeep(rest, today, day) as Omit<CaseRecord, "received" | "intake">;
    const rec = receivedIso(received, day);
    return {
      ...rendered,
      received: rec,
      intake: { ...intake, started: intake.started ? renderTokens(intake.started, today) : minusSeconds(rec, intake.duration_s) },
    } as CaseRecord;
  });
  return out.sort((a, b) => Date.parse(b.received) - Date.parse(a.received));
}

function parse(iso: string): { date: Date; dateOnly: boolean; monthOnly: boolean } | null {
  if (/^\d{4}-\d{2}$/.test(iso)) return { date: new Date(`${iso}-01T12:00:00+05:30`), dateOnly: true, monthOnly: true };
  if (/^\d{4}-\d{2}-\d{2}$/.test(iso)) return { date: new Date(`${iso}T12:00:00+05:30`), dateOnly: true, monthOnly: false };
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : { date: d, dateOnly: false, monthOnly: false };
}

/** "14 Nov 2026" (IST); "Nov 2026" for a month; the input itself if it is not a date. */
export function formatDate(iso: string | undefined | null): string {
  if (!iso) return "";
  const p = parse(iso);
  if (!p) return iso;
  const d = istDay(p.date);
  return p.monthOnly ? `${MONTHS_SHORT[d.m]} ${d.y}` : showDay(d);
}

/** "14 Nov 2026, 10:42" (IST, 24-hour). */
export function formatDateTime(iso: string | undefined | null): string {
  if (!iso) return "";
  const p = parse(iso);
  if (!p) return iso;
  if (p.dateOnly) return formatDate(iso);
  const time = new Intl.DateTimeFormat("en-GB", {
    timeZone: TZ, hour: "2-digit", minute: "2-digit", hour12: false,
  }).format(p.date);
  return `${formatDate(iso)}, ${time}`;
}
