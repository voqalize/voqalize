/**
 * Human labels for the console and the case report, read from the intake graph
 * (`data/intake.json`): categories, issue types, teams, priorities with their
 * SLAs, reporter types, anonymity modes and every field's options. Nothing here
 * is authored twice; a missing id falls back to a readable form of the id.
 */
import intake from "../../../data/intake.json";
import type { CaseRecord, Kind, Priority, Status } from "../data/types";

type Opt = { id: string; label: string; detail?: string };
type Field = { step: string; label: string; options?: Opt[]; options_from?: string };
interface Category {
  id: string;
  label: string;
  short: string;
  issue_types: string[];
  policy: string;
  routing: string[];
  default_priority: Priority;
}

const G = intake as unknown as {
  categories: Category[];
  issue_types: Record<string, string>;
  teams: Record<string, { label: string; note?: string }>;
  priorities: { id: Priority; label: string; sla: string }[];
  reporter_types: Opt[];
  anonymity: Opt[];
  fields: Record<string, Field>;
  when_kinds: Opt[];
  person_kinds: Opt[];
};

export const CATEGORIES = G.categories;
export const PRIORITIES = G.priorities;
export const REPORTER_TYPES = G.reporter_types;
export const ANONYMITY = G.anonymity;
export const FIELDS = G.fields;

const humanise = (id: string) => id.replace(/[_-]+/g, " ").replace(/^\w/, (c) => c.toUpperCase());

export const categoryOf = (id?: string) => CATEGORIES.find((c) => c.id === id);
export const categoryLabel = (id?: string) => (id ? categoryOf(id)?.label ?? humanise(id) : "");
export const categoryShort = (id?: string) => (id ? categoryOf(id)?.short ?? humanise(id) : "");
export const issueLabel = (id: string) => G.issue_types[id] ?? humanise(id);
export const teamLabel = (id: string) =>
  G.teams[id]?.label ?? ({ hr_ops: "HR Operations", customer_care: "Customer Care" } as Record<string, string>)[id] ?? humanise(id);
export const teamNote = (id: string) => G.teams[id]?.note;
export const priorityInfo = (p?: Priority) => G.priorities.find((x) => x.id === p);
export const priorityLabel = (p?: Priority) => priorityInfo(p)?.label ?? "";
export const reporterLabel = (id: string) => G.reporter_types.find((r) => r.id === id)?.label ?? humanise(id);
export const anonymityLabel = (id: string) => G.anonymity.find((a) => a.id === id)?.label ?? humanise(id);
export const personKindLabel = (id: string) => G.person_kinds.find((p) => p.id === id)?.label ?? humanise(id);
export const whenKindLabel = (id: string) => G.when_kinds.find((p) => p.id === id)?.label ?? humanise(id);

export const STATUS_LABEL: Record<Status, string> = {
  new: "New",
  triaged: "Triaged",
  investigating: "Under investigation",
  closed: "Closed",
};
export const STATUSES: Status[] = ["new", "triaged", "investigating", "closed"];
export const KIND_LABEL: Record<Kind, string> = {
  ethics: "Ethics case",
  service: "Customer care (redirected)",
  hr: "HR grievance",
};

/** A field's human label, and an answer rendered in words (option labels, lists, amounts). */
export function fieldLabel(id: string): string {
  return G.fields[id]?.label ?? humanise(id);
}
function optionsOf(f?: Field): Opt[] {
  if (!f) return [];
  if (f.options) return f.options;
  if (f.options_from === "reporter_types") return G.reporter_types;
  if (f.options_from === "anonymity") return G.anonymity;
  return [];
}
export function answerText(id: string, v: unknown): string {
  if (v == null || v === "") return "";
  const f = G.fields[id];
  const opts = optionsOf(f);
  const one = (x: unknown): string => {
    if (x === "prefer_not_to_say") return "Prefer not to say";
    if (typeof x === "string") return opts.find((o) => o.id === x)?.label ?? (f?.step === "category" ? categoryLabel(x) : x);
    if (typeof x === "number") return f?.step === "amount" ? inr(x) : x.toLocaleString("en-IN");
    if (typeof x === "boolean") return x ? "Yes" : "No";
    if (x && typeof x === "object") {
      const o = x as Record<string, unknown>;
      if (typeof o.label === "string") return o.label;
      if (typeof o.kind === "string") return [whenKindLabel(o.kind), o.start, o.end, o.note].filter(Boolean).join(", ");
      return Object.values(o).filter((y) => typeof y === "string" || typeof y === "number").join(", ");
    }
    return String(x);
  };
  return Array.isArray(v) ? v.map(one).filter(Boolean).join("; ") : one(v);
}

/** ₹1,50,000 (Indian grouping). */
export function inr(n: number): string {
  return `₹${Math.round(n).toLocaleString("en-IN")}`;
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
/** Parts of an ISO datetime in IST. */
function ist(iso: string): Date | null {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return null;
  return new Date(t + 5.5 * 3600_000);
}
/** 14 Nov 2026 */
export function fmtDate(iso?: string): string {
  if (!iso) return "";
  const d = ist(iso);
  if (!d) return iso;
  return `${String(d.getUTCDate()).padStart(2, "0")} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`;
}
/** 14 Nov 2026, 18:40 */
export function fmtDateTime(iso?: string): string {
  if (!iso) return "";
  const d = ist(iso);
  if (!d) return iso;
  return `${fmtDate(iso)}, ${String(d.getUTCHours()).padStart(2, "0")}:${String(d.getUTCMinutes()).padStart(2, "0")}`;
}
/** 7m 40s */
export function fmtDuration(s: number): string {
  if (!s || s < 0) return "–";
  const m = Math.floor(s / 60);
  const r = Math.round(s % 60);
  return m ? `${m}m ${String(r).padStart(2, "0")}s` : `${r}s`;
}
export function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

export function reporterShown(c: CaseRecord): string {
  return c.reporter.anonymity === "anonymous" ? "Anonymous" : reporterLabel(c.reporter.relationship);
}
