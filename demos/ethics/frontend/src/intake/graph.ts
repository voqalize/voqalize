/**
 * The intake graph (`data/intake.json`), typed. One source for what the agent
 * asks and what the workspace shows; the brain reads the same file
 * (backend/intake.py). Nothing here re-authors it: options named by
 * `options_from` are resolved, every field gets its id, and the lookups the
 * steps and rules need are derived.
 */
import raw from "../../../data/intake.json";
import type { Priority } from "../data/types";

export type Track = "ethics" | "danger" | "service" | "hr";
export const TRACK_IDS: Track[] = ["ethics", "danger", "service", "hr"];
export type StepType = "text" | "category" | "choice" | "multi" | "amount" | "number" | "date" | "place" | "people" | "evidence" | "anonymity" | "review" | "noted";
export type Anonymity = "named" | "confidential" | "anonymous";
export type Condition = Record<string, string[] | number>;

export interface Option {
  id: string;
  label: string;
  detail?: string;
}

export interface Field {
  id: string;
  step: StepType;
  label: string;
  ask: string;
  required: boolean;
  hint?: string;
  options: Option[];
  when?: Record<string, string[]>;
  unless?: Record<string, string[]>;
  detail_field?: string;
  inline?: boolean;
}

export interface Category {
  id: string;
  label: string;
  short: string;
  issue_types: string[];
  policy: string;
  routing: string[];
  default_priority: Priority;
  trauma_informed?: boolean;
  questions: string[];
}

export interface Stage {
  id: string;
  label: string;
}

interface RawField extends Omit<Field, "id" | "options"> {
  options?: Option[];
  options_from?: "reporter_types" | "anonymity";
}

interface Raw {
  stages: Stage[];
  tracks: Record<Track, { label: string; steps: string[] }>;
  reporter_types: Option[];
  anonymity: Option[];
  teams: Record<string, { label: string; note?: string }>;
  categories: Category[];
  issue_types: Record<string, string>;
  fields: Record<string, RawField>;
  when_kinds: Option[];
  person_kinds: Option[];
  priorities: { id: Priority; label: string; sla: string }[];
  priority_rules: { if: Condition; priority: Priority; reason: string }[];
  routing_rules: { if: Condition; add: string[] }[];
}

const R = raw as unknown as Raw;

export const STAGES = R.stages;
export const TRACKS = R.tracks;
export const REPORTER_TYPES = R.reporter_types;
export const ANONYMITY = R.anonymity as (Option & { id: Anonymity })[];
export const TEAMS = R.teams;
export const CATEGORIES = R.categories;
export const ISSUE_TYPES = R.issue_types;
export const WHEN_KINDS = R.when_kinds;
export const PERSON_KINDS = R.person_kinds;
export const PRIORITIES = R.priorities;
export const PRIORITY_RULES = R.priority_rules;
export const ROUTING_RULES = R.routing_rules;

export const FIELDS: Record<string, Field> = Object.fromEntries(
  Object.entries(R.fields).map(([id, f]) => {
    const options = f.options ?? (f.options_from ? R[f.options_from] : []);
    const { options_from: _from, ...rest } = f;
    return [id, { ...rest, id, options }];
  }),
);

export const fieldOf = (id: string): Field | undefined => FIELDS[id];
export const categoryOf = (id: unknown): Category | undefined => CATEGORIES.find((c) => c.id === id);
export const issueLabel = (id: string) => ISSUE_TYPES[id] ?? id;
export const teamLabel = (id: string) => TEAMS[id]?.label ?? (id === "hr_ops" ? "HR Operations" : id);
export const priorityInfo = (p: Priority | undefined) => PRIORITIES.find((x) => x.id === p);
/** The answer a caller gives when they decline a question: accepted on every choice field, by voice or click. */
export const DECLINE = { id: "prefer_not_to_say", label: "Prefer not to say" } as const;

export const optionLabel = (field: string, id: string) =>
  id === DECLINE.id ? DECLINE.label : (FIELDS[field]?.options.find((o) => o.id === id)?.label ?? id);

/** The category a category-specific question belongs to, if it is one. */
export const categoryOfQuestion = (field: string): Category | undefined => CATEGORIES.find((c) => c.questions.includes(field));

/** The field shown inline inside another step (`reported_outcome` inside `reported_before`), keyed by the host. */
export const INLINE: Record<string, string> = Object.fromEntries(
  Object.values(FIELDS)
    .filter((f) => f.detail_field)
    .map((f) => [f.id, f.detail_field!]),
);

/** The step a field is shown in: itself, or the step that hosts it inline. */
export function stepOfField(field: string): string {
  for (const [host, inline] of Object.entries(INLINE)) if (inline === field) return host;
  return field;
}

/** Every step a track can ever have (every category's questions in place of `@category`). */
export function allStepsOf(track: Track): string[] {
  return TRACKS[track].steps.flatMap((s) => (s === "@category" ? CATEGORIES.flatMap((c) => c.questions) : [s]));
}

/** The first track (in the order ethics, danger, service, hr) that has this step, for a move made before a workspace is open. */
export const trackForStep = (step: string): Track | undefined => TRACK_IDS.find((t) => allStepsOf(t).includes(stepOfField(step)));

/** Short words for a track. */
export const trackLabel = (t: Track) => TRACKS[t].label;
