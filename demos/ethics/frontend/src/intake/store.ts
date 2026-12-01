/**
 * The intake workspace's one controller. Every click, every keystroke and every
 * Stage move (`stage/performers.ts`) calls these same functions, so voice and
 * hand always do the same thing.
 *
 * Kept in `sessionStorage` (`ethics-intake-v1`, CONTRACT.md) so a reload
 * mid-call keeps the report. Two things never are: evidence FILES (a browser
 * cannot store them there; after a reload the names and sizes stay and each is
 * marked to be added again) and the reporter's typed name, email and phone
 * (they live only in this page's memory, and never leave it, X9).
 *
 * State events (CONTRACT.md, "Page → brain") go out through `setEmitter`,
 * which `stage/host.ts` installs; `by` (visitor or agent) is decided there.
 */
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import type { Kind } from "../data/types";
import {
  type Anonymity,
  ANONYMITY,
  type Track,
  FIELDS,
  INLINE,
  categoryOf,
  issueLabel,
  optionLabel,
  stepOfField,
  DECLINE,
} from "./graph";
import { type Answers, visibleSteps } from "./rules";

export type PersonKind = "subject" | "witness" | "affected";
export interface Person {
  id: string;
  kind: PersonKind;
  role: string;
  name?: string;
  unit_code?: string;
  note?: string;
}

export interface Evidence {
  id: string;
  name: string;
  size: number;
  type: string;
  /** An object URL for the file, while it is in this page's memory. */
  url?: string;
  /** The file was added before a reload: its name and size are kept, the file itself is not. */
  lost?: boolean;
}

export interface WhenValue {
  kind: "date" | "period" | "ongoing" | "unsure";
  start?: string;
  end?: string;
  note?: string;
}

export interface PlaceValue {
  unit_code?: string;
  city?: string;
  state?: string;
  pin?: string;
  note?: string;
}

/** The agent's write-up for the review step (`intake.review`). */
export interface Review {
  title: string;
  summary: string;
  timeline: string[];
  statements?: string[];
  triage: string[];
  next_steps: string[];
  questions: string[];
}

export interface Contact {
  name: string;
  email: string;
  phone: string;
}

export interface Filed {
  ref: string;
  /** Submitted ethics cases only: the 6-digit follow-up PIN, shown once. */
  pin?: string;
  kind: Kind;
  title: string;
  summary?: string;
  routing?: string[];
  priority?: string;
}

export type By = "visitor" | "agent";
export type Emit = (id: string, data: Record<string, unknown>) => void;

let emit: Emit = () => {};
let who: () => By = () => "visitor";
/** Install where state events go and who is acting (stage/host.ts). */
export function setEmitter(fn: Emit, author?: () => By): void {
  emit = fn;
  if (author) who = author;
}

/** Send a state event through the installed emitter (report.ts: submitted, noted). */
export const emitEvent: Emit = (id, data) => emit(id, data);

// Typing sends one event per field, after a pause.
const timers = new Map<string, ReturnType<typeof setTimeout>>();
function emitSoon(key: string, id: string, data: () => Record<string, unknown>, ms = 700) {
  const by = who();
  clearTimeout(timers.get(key));
  timers.set(
    key,
    setTimeout(() => {
      timers.delete(key);
      // Keep the author it had when it was typed or filled.
      const was = who;
      who = () => by;
      try {
        emit(id, data());
      } finally {
        who = was;
      }
    }, ms),
  );
}

const uid = () => Math.random().toString(36).slice(2, 10);

export interface IntakeState {
  track: Track | null;
  step: string | null;
  answers: Answers;
  /** Who filled each field last, for the "filled from what you said" note. */
  filledBy: Record<string, By>;
  approx: Record<string, boolean>;
  evidence: Evidence[];
  evidenceNote: string;
  contact: Contact;
  review: Review | null;
  filed: Filed | null;
  started: string | null;
  /** Whether a call was ever up while this report was taken (the record's channel). */
  voice: boolean;

  begin(track: Track): void;
  openStep(step: string): void;
  next(): void;
  back(): void;
  setAnswer(field: string, value: unknown): void;
  toggleOption(field: string, option: string): void;
  setCategory(category: string, issueTypes?: string[]): void;
  toggleIssue(issue: string): void;
  setApprox(field: string, approx: boolean): void;
  upsertPerson(p: Omit<Person, "id"> & { id?: string }): Person;
  removePerson(id: string): void;
  setPeopleNone(none: boolean): void;
  addFiles(files: File[]): { added: Evidence[]; refused: string[] };
  removeEvidence(id: string): void;
  setEvidenceNote(text: string): void;
  setAnonymity(mode: Anonymity): void;
  setContact(patch: Partial<Contact>): void;
  setReview(review: Review): void;
  setFiled(filed: Filed): void;
  markVoice(): void;
  reset(): void;
}

export const MAX_FILES = 10;
export const MAX_BYTES = 20 * 1024 * 1024;

const EMPTY = {
  track: null,
  step: null,
  answers: {} as Answers,
  filledBy: {} as Record<string, By>,
  approx: {} as Record<string, boolean>,
  evidence: [] as Evidence[],
  evidenceNote: "",
  contact: { name: "", email: "", phone: "" },
  review: null,
  filed: null,
  started: null,
  voice: false,
};

const hasContact = (c: Contact) => !!(c.name.trim() || c.email.trim() || c.phone.trim());

/** Human words for an answer, for the event's `label` and the progress rail. */
export function answerLabel(field: string, value: unknown): string {
  const f = FIELDS[field];
  if (value == null || value === "") return "";
  if (field === "category") return categoryOf(value)?.label ?? String(value);
  if (Array.isArray(value)) return value.map((v) => optionLabel(field, String(v))).join(", ");
  if (f?.step === "choice" || f?.step === "anonymity") return optionLabel(field, String(value));
  if (typeof value === "string") return value.length > 80 ? `${value.slice(0, 77)}…` : value;
  return String(value);
}

/** sessionStorage behind try/catch: a private window or blocked storage just means no reload memory. */
const safeSession = {
  getItem(k: string) {
    try {
      return sessionStorage.getItem(k);
    } catch {
      return null;
    }
  },
  setItem(k: string, v: string) {
    try {
      sessionStorage.setItem(k, v);
    } catch {
      /* storage unavailable */
    }
  },
  removeItem(k: string) {
    try {
      sessionStorage.removeItem(k);
    } catch {
      /* storage unavailable */
    }
  },
};

export const useIntake = create<IntakeState>()(
  persist(
    (set, get) => {
      const stepsNow = () => {
        const s = get();
        return s.track ? visibleSteps(s.track, s.answers) : [];
      };
      const mark = (field: string) => ({ ...get().filledBy, [field]: who() });
      return {
        ...EMPTY,

        begin(track) {
          const s = get();
          const same = s.track === track;
          const steps = visibleSteps(track, s.answers);
          // Switching tracks keeps what was filled; the step moves only if this track has no such step.
          const step = same && s.step && steps.includes(s.step) ? s.step : (steps.find((x) => s.step === x) ?? steps[0] ?? null);
          set({ track, step, started: s.started ?? new Date().toISOString(), filed: same ? s.filed : null });
          if (!same) emit("intake.opened", { track });
          if (step && step !== s.step) emit("intake.step_opened", { track, step });
        },

        openStep(step) {
          const s = get();
          if (!s.track || s.step === step) return;
          set({ step });
          emit("intake.step_opened", { track: s.track, step });
        },

        next() {
          const steps = stepsNow();
          const i = steps.indexOf(get().step ?? "");
          const to = steps[Math.min(steps.length - 1, i + 1)];
          if (to) get().openStep(to);
        },

        back() {
          const steps = stepsNow();
          const i = steps.indexOf(get().step ?? "");
          if (i > 0) get().openStep(steps[i - 1]!);
        },

        setAnswer(field, value) {
          const f = FIELDS[field];
          const answers = { ...get().answers };
          if (value == null || value === "" || (Array.isArray(value) && !value.length)) delete answers[field];
          else answers[field] = value;
          set({ answers, filledBy: mark(field) });
          const label = answerLabel(field, value) || "cleared";
          const data = () => {
            const v = get().answers[field];
            const base: Record<string, unknown> = { field, label: answerLabel(field, v) || "cleared" };
            if (Array.isArray(v)) return { ...base, value: v.join(","), values: v.map(String) };
            if (v && typeof v === "object") return { ...base, value: JSON.stringify(v) };
            return { ...base, value: v == null ? "" : String(v) };
          };
          // Typing and free text: one event after a pause. Choices: at once.
          if (f?.step === "text" || f?.step === "amount" || f?.step === "number" || f?.step === "date" || f?.step === "place") emitSoon(field, "intake.changed", data);
          else emit("intake.changed", { ...data(), label });
        },

        toggleOption(field, option) {
          const f = FIELDS[field];
          if (f?.step === "multi") {
            const now = (get().answers[field] as string[] | undefined) ?? [];
            // "Nothing for now" stands alone.
            let next = now.includes(option) ? now.filter((x) => x !== option) : [...now, option];
            for (const alone of ["none", DECLINE.id]) {
              if (option === alone && next.includes(alone)) next = [alone];
              else next = next.filter((x) => x !== alone || option === alone);
            }
            get().setAnswer(field, next);
          } else get().setAnswer(field, option);
        },

        setCategory(category, issueTypes) {
          const cat = categoryOf(category);
          if (!cat) return;
          const s = get();
          const answers: Answers = { ...s.answers, category };
          const keep = s.answers.category === category && !issueTypes ? ((s.answers.issue_types as string[] | undefined) ?? []) : [];
          const types = (issueTypes ?? keep).filter((t) => cat.issue_types.includes(t));
          // A category with one issue type has it chosen.
          const chosen = cat.issue_types.length === 1 ? cat.issue_types : types;
          if (chosen.length) answers.issue_types = chosen;
          else delete answers.issue_types;
          set({ answers, filledBy: { ...mark("category"), issue_types: who() } });
          emit("intake.changed", {
            field: "category",
            value: category,
            values: chosen,
            label: chosen.length ? `${cat.label}: ${chosen.map(issueLabel).join(", ")}` : cat.label,
          });
        },

        toggleIssue(issue) {
          const s = get();
          const cat = categoryOf(s.answers.category);
          if (!cat) return;
          const now = (s.answers.issue_types as string[] | undefined) ?? [];
          get().setCategory(cat.id, now.includes(issue) ? now.filter((x) => x !== issue) : [...now, issue]);
        },

        setApprox(field, approx) {
          set({ approx: { ...get().approx, [field]: approx } });
        },

        upsertPerson(p) {
          const s = get();
          const people = ((s.answers.people as Person[] | undefined) ?? []).slice();
          const same = (x: Person) => (p.id ? x.id === p.id : !!p.name && x.name?.toLowerCase() === p.name.toLowerCase() && x.role.toLowerCase() === p.role.toLowerCase());
          const at = people.findIndex(same);
          const person: Person = { ...(at >= 0 ? people[at] : {}), ...p, id: at >= 0 ? people[at]!.id : (p.id ?? uid()) } as Person;
          for (const k of ["name", "unit_code", "note"] as const) if (!person[k]) delete person[k];
          if (at >= 0) people[at] = person;
          else people.push(person);
          const answers: Answers = { ...s.answers, people };
          delete answers.people_none;
          set({ answers, filledBy: mark("people") });
          emit("person.changed", { count: people.length, label: `${at >= 0 ? "updated" : "added"} ${personLabel(person)}` });
          return person;
        },

        removePerson(id) {
          const s = get();
          const people = ((s.answers.people as Person[] | undefined) ?? []).filter((x) => x.id !== id);
          const gone = ((s.answers.people as Person[] | undefined) ?? []).find((x) => x.id === id);
          const answers: Answers = { ...s.answers, people };
          if (!people.length) delete answers.people;
          set({ answers, filledBy: mark("people") });
          emit("person.changed", { count: people.length, label: gone ? `removed ${personLabel(gone)}` : "removed a person" });
        },

        setPeopleNone(none) {
          const answers = { ...get().answers };
          if (none) answers.people_none = true;
          else delete answers.people_none;
          set({ answers, filledBy: mark("people") });
          const count = ((answers.people as Person[] | undefined) ?? []).length;
          emit("person.changed", { count, label: none ? "no one else to add" : "will add people" });
        },

        addFiles(files) {
          const s = get();
          const added: Evidence[] = [];
          const refused: string[] = [];
          for (const file of files) {
            if (s.evidence.length + added.length >= MAX_FILES) {
              refused.push(`${file.name}: up to ${MAX_FILES} files`);
              continue;
            }
            if (file.size > MAX_BYTES) {
              refused.push(`${file.name}: larger than 20 MB`);
              continue;
            }
            let url: string | undefined;
            try {
              url = URL.createObjectURL(file);
            } catch {
              url = undefined;
            }
            added.push({ id: uid(), name: file.name, size: file.size, type: file.type || "application/octet-stream", url });
          }
          if (added.length) {
            const evidence = [...s.evidence, ...added];
            set({ evidence, answers: { ...s.answers, evidence: evidence.map((e) => e.name) } });
            sendEvidence(`added ${added.map((e) => e.name).join(", ")}`);
          }
          return { added, refused };
        },

        removeEvidence(id) {
          const s = get();
          const gone = s.evidence.find((e) => e.id === id);
          if (gone?.url) {
            try {
              URL.revokeObjectURL(gone.url);
            } catch {
              /* already gone */
            }
          }
          const evidence = s.evidence.filter((e) => e.id !== id);
          const answers = { ...s.answers };
          if (evidence.length) answers.evidence = evidence.map((e) => e.name);
          else delete answers.evidence;
          set({ evidence, answers });
          sendEvidence(gone ? `removed ${gone.name}` : "removed a file");
        },

        setEvidenceNote(text) {
          set({ evidenceNote: text, filledBy: mark("evidence_described") });
          emitSoon("evidence_note", "evidence.changed", () => evidenceData(text.trim() ? "described evidence they cannot upload" : "cleared the evidence note"));
        },

        setAnonymity(mode) {
          const s = get();
          const label = ANONYMITY.find((a) => a.id === mode)?.label ?? mode;
          const answers = { ...s.answers, anonymity: mode };
          // Fully anonymous: whatever was typed is dropped from the page too.
          const contact = mode === "anonymous" ? { name: "", email: "", phone: "" } : s.contact;
          set({ answers, contact, filledBy: mark("anonymity") });
          emit("intake.changed", { field: "anonymity", value: mode, label });
          if (mode === "anonymous" && hasContact(s.contact)) emit("contact.changed", { label: "cleared their contact" });
        },

        setContact(patch) {
          const before = hasContact(get().contact);
          const contact = { ...get().contact, ...patch };
          set({ contact });
          const after = hasContact(contact);
          // Only that something was given or cleared ever leaves the page; never what (X9).
          if (before !== after) emitSoon("contact", "contact.changed", () => ({ label: hasContact(get().contact) ? "gave a name and contact" : "cleared their contact" }), 500);
        },

        setReview(review) {
          set({ review });
        },

        setFiled(filed) {
          set({ filed });
        },

        markVoice() {
          if (!get().voice) set({ voice: true });
        },

        reset() {
          for (const e of get().evidence) if (e.url) URL.revokeObjectURL(e.url);
          set({ ...EMPTY, contact: { name: "", email: "", phone: "" } });
        },
      };

      function evidenceData(label: string) {
        const ev = get().evidence;
        return { count: ev.length, names: ev.map((e) => `${e.name} (${e.type}, ${fmtBytes(e.size)})`), label };
      }
      function sendEvidence(label: string) {
        emit("evidence.changed", evidenceData(label));
      }
    },
    {
      name: "ethics-intake-v1",
      version: 1,
      storage: createJSONStorage(() => safeSession),
      // Never the typed contact; evidence without its in-memory URL.
      partialize: (s) => ({
        track: s.track,
        step: s.step,
        answers: s.answers,
        filledBy: s.filledBy,
        approx: s.approx,
        evidence: s.evidence.map(({ url: _url, ...e }) => e),
        evidenceNote: s.evidenceNote,
        review: s.review,
        filed: s.filed,
        started: s.started,
        voice: s.voice,
      }),
      merge: (persisted, current) => {
        const p = (persisted ?? {}) as Partial<IntakeState>;
        return { ...current, ...p, evidence: (p.evidence ?? []).map((e) => ({ ...e, url: undefined, lost: true })), contact: current.contact };
      },
    },
  ),
);

export function personLabel(p: Pick<Person, "kind" | "role" | "name">): string {
  const kind = p.kind === "subject" ? "person reported" : p.kind;
  return `${p.name ? `${p.name}, ` : ""}${p.role} (${kind})`;
}

export function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  return `${(n / 1024 / 1024).toFixed(n < 10 * 1024 * 1024 ? 1 : 0)} MB`;
}

/** The visible steps right now (a hook-free read, for performers and tests). */
export function stepsNow(): string[] {
  const s = useIntake.getState();
  return s.track ? visibleSteps(s.track, s.answers) : [];
}

/** The step a field lives in, if the open track shows it now. */
export function stepShowing(field: string): string | null {
  const step = stepOfField(field);
  return stepsNow().includes(step) ? step : null;
}

export { INLINE };
