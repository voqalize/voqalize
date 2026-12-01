/**
 * CONTRACT.md "Rules", the page's half (the brain's is backend/intake.py; both
 * must give the same answers, and `rules.test.ts` replays the brain's
 * `data/rules_cases.json` through this file to prove it).
 *
 * Answers are a flat record by field id: a choice is its option id, a multi a
 * list of ids, text a string, a number or amount a number (or `{value}`), a
 * date `{kind, start?, end?, note?}`, a place `{unit_code?, city?, pin?,
 * note?}`. `category` and `issue_types` sit beside them, and `people` (a list)
 * with `people_none: true` for an explicit "no one else". `track` is passed
 * separately; `category` and `track` are both testable keys in conditions.
 */
import type { Priority } from "../data/types";
import {
  CATEGORIES,
  type Condition,
  FIELDS,
  INLINE,
  ISSUE_TYPES,
  PRIORITY_RULES,
  ROUTING_RULES,
  TEAMS,
  type Track,
  TRACKS,
  categoryOf,
} from "./graph";

export type Answers = Record<string, unknown>;

const RANK: Record<Priority, number> = { low: 0, medium: 1, high: 2, critical: 3 };

/** A number from a number answer, `{value}` or a numeric string. */
export function num(v: unknown): number | null {
  if (typeof v === "number" && Number.isFinite(v)) return v;
  if (v && typeof v === "object" && "value" in v) return num((v as { value: unknown }).value);
  if (typeof v === "string" && v.trim() !== "" && Number.isFinite(Number(v))) return Number(v);
  return null;
}

/** The answer under `key` as a list of strings (`track` and `category` included). */
function valuesOf(key: string, track: Track | null, answers: Answers): string[] {
  const v = key === "track" ? track : answers[key];
  if (v == null) return [];
  if (Array.isArray(v)) return v.map(String);
  if (typeof v === "object") return [];
  return [String(v)];
}

/** Every key holds: the answer includes one of the listed values (a missing answer fails); the two thresholds compare numbers. */
export function holds(cond: Condition, track: Track | null, answers: Answers): boolean {
  return Object.entries(cond).every(([key, want]) => {
    if (key === "amount_at_least") {
      const amounts = ["brib_amount", "fraud_amount", "coi_value"].map((f) => num(answers[f])).filter((n): n is number => n != null);
      return amounts.length > 0 && Math.max(...amounts) >= Number(want);
    }
    if (key === "data_count_at_least") {
      const n = num(answers.data_count);
      return n != null && n >= Number(want);
    }
    const have = valuesOf(key, track, answers);
    return Array.isArray(want) && want.some((w) => have.includes(String(w)));
  });
}

/** A field shows when its `when` holds and its `unless` does not. */
export function fieldShown(id: string, track: Track | null, answers: Answers): boolean {
  const f = FIELDS[id];
  if (!f) return false;
  if (f.when && !holds(f.when, track, answers)) return false;
  if (f.unless && holds(f.unless, track, answers)) return false;
  return true;
}

/** The visible steps of a track, in order: `@category` becomes the chosen category's questions (none before one is chosen). */
export function visibleSteps(track: Track, answers: Answers): string[] {
  const cat = categoryOf(answers.category);
  return TRACKS[track].steps.flatMap((s) => (s === "@category" ? (cat?.questions ?? []) : [s])).filter((s) => fieldShown(s, track, answers));
}

/** The visible fields (steps plus the inline ones shown inside them). */
export function visibleFields(track: Track, answers: Answers): string[] {
  return visibleSteps(track, answers).flatMap((s) => (INLINE[s] && fieldShown(INLINE[s]!, track, answers) ? [s, INLINE[s]!] : [s]));
}

/** Whether a field has an answer. "Don't know" / "prefer not to say" options count; `when` "unsure" counts. */
export function isAnswered(id: string, answers: Answers): boolean {
  const f = FIELDS[id];
  const v = answers[id];
  if (id === "people") return (Array.isArray(answers.people) && answers.people.length > 0) || answers.people_none === true;
  if (!f) return v != null && v !== "";
  switch (f.step) {
    case "multi":
      return Array.isArray(v) && v.length > 0;
    case "text":
    case "choice":
    case "category":
    case "anonymity":
      return typeof v === "string" && v.trim() !== "";
    case "amount":
    case "number":
      return num(v) != null;
    case "date":
      return !!v && typeof v === "object" && typeof (v as { kind?: unknown }).kind === "string";
    case "place": {
      const p = (v ?? {}) as Record<string, unknown>;
      return !!v && typeof v === "object" && ["unit_code", "city", "pin", "note"].some((k) => typeof p[k] === "string" && (p[k] as string).trim() !== "");
    }
    case "evidence":
      return Array.isArray(v) && v.length > 0;
    default:
      return false;
  }
}

/** Visible required fields with no answer yet. */
export function missingRequired(track: Track, answers: Answers): string[] {
  return visibleFields(track, answers).filter((id) => FIELDS[id]?.required && !isAnswered(id, answers));
}

/** Visible fields still unanswered, required or not, in order (review and noted aside): what the agent can still ask. */
export function openFields(track: Track, answers: Answers): string[] {
  return visibleFields(track, answers).filter((id) => id !== "review" && id !== "noted" && !isAnswered(id, answers));
}

/** Review can open (and Submit works) once every visible required field is answered; only tracks with a review step. */
export const readyForReview = (track: Track, answers: Answers) => TRACKS[track].steps.includes("review") && missingRequired(track, answers).length === 0;

export interface PriorityResult {
  priority: Priority | null;
  reasons: string[];
}

/**
 * The highest of the category's default and every matching rule; reasons from
 * the rules at that level, else the default line. Customer-care and HR notes
 * have no priority, and neither has a concern with no category and no rule.
 */
export function priorityOf(track: Track, answers: Answers): PriorityResult {
  if (track === "service" || track === "hr") return { priority: null, reasons: [] };
  const cat = categoryOf(answers.category);
  const hits = PRIORITY_RULES.filter((r) => holds(r.if, track, answers));
  let priority: Priority | null = cat?.default_priority ?? null;
  for (const h of hits) if (priority == null || RANK[h.priority] > RANK[priority]) priority = h.priority;
  if (priority == null) return { priority: null, reasons: [] };
  const reasons = hits.filter((h) => h.priority === priority).map((h) => h.reason);
  if (reasons.length) return { priority, reasons: [...new Set(reasons)] };
  return { priority, reasons: [`${cat?.short ?? "These"} concerns are ${priority} by default`] };
}

export interface RoutingResult {
  routing: string[];
  note?: string;
}

/** The category's routing, then each matching rule's additions, de-duplicated in order; the note is the first team's. */
export function routingOf(track: Track, answers: Answers): RoutingResult {
  if (track === "service" || track === "hr") return { routing: [] };
  const cat = categoryOf(answers.category);
  const out: string[] = [...(cat?.routing ?? [])];
  for (const r of ROUTING_RULES) if (holds(r.if, track, answers)) for (const t of r.add) if (!out.includes(t)) out.push(t);
  const note = out[0] ? TEAMS[out[0]]?.note : undefined;
  return note ? { routing: out, note } : { routing: out };
}

/** One allegation per chosen issue type (or one for the category): label — title, the category, its policy. */
export function allegationsOf(answers: Answers, title: string): { text: string; category: string; policy: string }[] {
  const cat = categoryOf(answers.category);
  if (!cat) return [];
  const types = Array.isArray(answers.issue_types) && answers.issue_types.length ? (answers.issue_types as string[]) : [];
  const labels = types.length ? types.map((t) => ISSUE_TYPES[t] ?? t) : [cat.label];
  return labels.map((l) => ({ text: `${l} — ${title}`, category: cat.id, policy: cat.policy }));
}

export { CATEGORIES };
