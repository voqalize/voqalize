/**
 * The record a report becomes (CONTRACT.md "CaseRecord"), composed from the
 * workspace and the agent's write-up (`intake.review`), or, on the click-only
 * path with no write-up, from a plain summary of the fields. Submit (the
 * visitor's press) and Noted (service / HR) file it through the console's
 * store (`fileCase`, localStorage per browser) and tell the brain.
 */
import { fileCase, hashPin, nextRef, registerEvidenceUrl } from "../cases/store";
import { unitByCode } from "../data/company";
import type { CaseRecord, Kind } from "../data/types";
import { useLang } from "../voice/lang";
import { type Track, FIELDS, categoryOf, issueLabel, optionLabel, priorityInfo, teamLabel } from "./graph";
import { inr, placeLabel, whenLabel } from "./format";
import { allegationsOf, priorityOf, routingOf } from "./rules";
import { type Filed, type IntakeState, type Person, type PlaceValue, type Review, type WhenValue, emitEvent, useIntake } from "./store";

export const kindOf = (t: Track): Kind => (t === "service" ? "service" : t === "hr" ? "hr" : "ethics");

const str = (v: unknown) => (typeof v === "string" ? v.trim() : "");
const sentence = (s: string) => (s && !/[.!?]$/.test(s) ? `${s}.` : s);

/** A neutral title when the agent wrote none: what, and where. */
export function composedTitle(s: Pick<IntakeState, "track" | "answers">): string {
  const a = s.answers;
  const where = a.where as PlaceValue | undefined;
  const unit = unitByCode(where?.unit_code);
  const at = unit ? ` at ${unit.name}, ${unit.city}` : where?.city ? ` in ${where.city}` : "";
  if (s.track === "service") return `${optionLabel("service_kind", str(a.service_kind)) || "Customer care request"}${a.order_ref ? ` (${str(a.order_ref)})` : ""}`;
  if (s.track === "hr") return `HR request: ${optionLabel("hr_kind", str(a.hr_kind)).toLowerCase() || "general"}`;
  const cat = categoryOf(a.category);
  const types = (a.issue_types as string[] | undefined) ?? [];
  const what = types.length ? types.map(issueLabel).join(" and ") : (cat?.label ?? "Ethics concern");
  return `${s.track === "danger" ? "Urgent: " : ""}${what}${at}`;
}

/** A plain summary from the fields, for Submit without the agent's write-up. */
export function composedSummary(s: Pick<IntakeState, "track" | "answers">): string {
  const a = s.answers;
  if (s.track === "service" || s.track === "hr") {
    const kind = s.track === "service" ? optionLabel("service_kind", str(a.service_kind)) : optionLabel("hr_kind", str(a.hr_kind));
    return sentence(`${s.track === "service" ? "A customer" : "An employee"} asked for help with: ${kind || "a request"}${a.order_ref ? `, order ${str(a.order_ref)}` : ""}`);
  }
  const rel = optionLabel("relationship", str(a.relationship));
  const cat = categoryOf(a.category);
  const parts = [
    `${rel ? `A reporter (${rel.toLowerCase()})` : "A reporter"} raises ${cat ? `a ${cat.short.toLowerCase()} concern` : "a concern"}${a.where ? ` at ${placeLabel(a.where as PlaceValue)}` : ""}.`,
    str(a.description) ? `In their words: “${str(a.description)}”` : "",
    a.when ? `When: ${whenLabel(a.when as WhenValue)}.` : "",
  ];
  const people = (a.people as Person[] | undefined) ?? [];
  if (people.length) parts.push(`People named: ${people.map((p) => `${p.role}${p.name ? ` (${p.name})` : ""}, ${p.kind === "subject" ? "reported" : p.kind}`).join("; ")}.`);
  return parts.filter(Boolean).join(" ");
}

/** "12 Oct 2026 | Supervisor asked for ₹2,000" → {when, what}. */
export function parseTimeline(lines: string[] | undefined): { when: string; what: string }[] {
  return (lines ?? []).map((l) => {
    const i = l.indexOf("|");
    return i >= 0 ? { when: l.slice(0, i).trim(), what: l.slice(i + 1).trim() } : { when: "", what: l.trim() };
  });
}

const pin6 = () => {
  const b = new Uint32Array(1);
  try {
    crypto.getRandomValues(b);
  } catch {
    b[0] = Math.floor(Math.random() * 2 ** 32);
  }
  return String(b[0]! % 1_000_000).padStart(6, "0");
};

/** The record for the workspace as it stands (the ref and PIN hash are filled by `submitReport`). */
export function composeRecord(s: IntakeState, ref: string, now = new Date()): CaseRecord {
  const track = s.track ?? "ethics";
  const kind = kindOf(track);
  const a = s.answers;
  const review: Review | null = s.review;
  const title = review?.title?.trim() || composedTitle(s);
  const summary = review?.summary?.trim() || composedSummary(s);
  const place = (a.where ?? a.store ?? a.hr_unit) as PlaceValue | undefined;
  const unit = unitByCode(place?.unit_code);
  const anonymity = (a.anonymity as CaseRecord["reporter"]["anonymity"]) ?? "anonymous";
  const reporter: CaseRecord["reporter"] = { relationship: str(a.relationship) || (track === "service" ? "customer" : track === "hr" ? "employee_corporate" : "other"), anonymity };
  // Named or confidential: what the visitor typed, and only that.
  if (anonymity !== "anonymous") {
    if (s.contact.name.trim()) reporter.name = s.contact.name.trim();
    if (s.contact.email.trim()) reporter.email = s.contact.email.trim();
    if (s.contact.phone.trim()) reporter.phone = s.contact.phone.trim();
  }
  const started = s.started ?? now.toISOString();
  const rec: CaseRecord = {
    ref,
    kind,
    track,
    received: now.toISOString(),
    status: "new",
    assigned_team: kind === "service" ? "customer_care" : kind === "hr" ? "hr_ops" : "ethics_committee",
    title,
    reporter,
    summary,
    intake: { language: useLang.getState().lang, duration_s: Math.max(0, Math.round((now.getTime() - new Date(started).getTime()) / 1000)), channel: s.voice ? "voice" : "web", started },
    answers: { ...a },
    filed_here: true,
  };
  if (unit) rec.unit_code = unit.code;
  if (place && (place.city || place.pin || place.note || unit)) rec.location = { city: place.city ?? unit?.city, state: place.state ?? unit?.state, pin: place.pin ?? unit?.pin, note: place.note };
  if (kind === "service") {
    rec.service = { need: summary, ...(str(a.order_ref) ? { order_ref: str(a.order_ref) } : {}), ...(unit ? { store_code: unit.code } : {}) };
    rec.tags = [str(a.service_kind)].filter(Boolean);
    return rec;
  }
  if (kind === "hr") {
    rec.hr = { topic: optionLabel("hr_kind", str(a.hr_kind)) || "General", ...(unit ? { unit_code: unit.code } : {}) };
    return rec;
  }
  const p = priorityOf(track, a);
  const r = routingOf(track, a);
  rec.category = str(a.category) || undefined;
  rec.issue_types = (a.issue_types as string[] | undefined) ?? [];
  if (p.priority) {
    rec.priority = p.priority;
    rec.priority_reasons = p.reasons;
  }
  rec.routing = r.routing;
  if (r.note) rec.routing_note = r.note;
  rec.assigned_team = r.routing[0] ?? "ethics_committee";
  rec.allegations = allegationsOf(a, title);
  if (a.when) rec.when = a.when as CaseRecord["when"];
  rec.people = ((a.people as Person[] | undefined) ?? []).map(({ id: _id, ...x }) => x);
  rec.evidence = s.evidence.map((e) => ({ name: e.name, size: e.size, type: e.type }));
  if (s.evidenceNote.trim()) rec.evidence_described = s.evidenceNote.trim();
  rec.timeline = review ? parseTimeline(review.timeline) : a.when ? [{ when: whenLabel(a.when as WhenValue), what: str(a.description) || "What was reported" }] : [];
  if (review) {
    rec.triage = review.triage;
    rec.next_steps = review.next_steps;
    rec.questions = review.questions;
    if (review.statements?.length) rec.statements = review.statements;
  } else {
    rec.triage = composedTriage(s);
    if (str(a.description)) rec.statements = [str(a.description)];
  }
  rec.tags = [...(rec.issue_types ?? []), ...(rec.evidence.length ? ["evidence"] : [])];
  return rec;
}

/** Plain triage notes from the fields when the agent wrote none. */
function composedTriage(s: IntakeState): string[] {
  const a = s.answers;
  const out: string[] = [];
  if (a.when && a.where) out.push(`Gives a time (${whenLabel(a.when as WhenValue).toLowerCase()}) and a place (${placeLabel(a.where as PlaceValue)}).`);
  const people = (a.people as Person[] | undefined) ?? [];
  if (people.some((p) => p.kind === "witness")) out.push("Names at least one witness.");
  if (s.evidence.length) out.push(`${s.evidence.length} file${s.evidence.length > 1 ? "s" : ""} of evidence attached.`);
  if (a.how_known) out.push(`How they know: ${optionLabel("how_known", str(a.how_known)).toLowerCase()}.`);
  return out;
}

/** What the visitor's answer reads as on the review step, field by field. */
export function fieldValue(field: string, s: Pick<IntakeState, "answers" | "approx" | "evidence" | "evidenceNote">): string {
  const a = s.answers;
  const v = a[field];
  const f = FIELDS[field];
  if (field === "people") {
    const ps = (v as Person[] | undefined) ?? [];
    return ps.length ? ps.map((p) => `${p.name ? `${p.name}, ` : ""}${p.role}${p.kind === "subject" ? "" : ` (${p.kind})`}`).join("; ") : a.people_none ? "No one else" : "";
  }
  if (field === "evidence") {
    const n = s.evidence.length;
    return [n ? `${n} file${n > 1 ? "s" : ""}: ${s.evidence.map((e) => e.name).join(", ")}` : "", s.evidenceNote.trim() ? `Described: ${s.evidenceNote.trim()}` : ""].filter(Boolean).join(". ");
  }
  if (field === "category") {
    const cat = categoryOf(v);
    const types = (a.issue_types as string[] | undefined) ?? [];
    return cat ? `${cat.label}${types.length && cat.issue_types.length > 1 ? `: ${types.map(issueLabel).join(", ")}` : ""}` : "";
  }
  if (v == null || v === "") return "";
  switch (f?.step) {
    case "date":
      return whenLabel(v as WhenValue);
    case "place":
      return placeLabel(v as PlaceValue);
    case "amount":
      return typeof v === "number" ? `${s.approx[field] !== false ? "About " : ""}${inr(v)}` : "";
    case "number":
      return typeof v === "number" ? `${s.approx[field] !== false ? "About " : ""}${v.toLocaleString("en-IN")}` : "";
    case "multi":
      return (v as string[]).map((x) => optionLabel(field, x)).join(", ");
    case "choice":
    case "anonymity":
      return optionLabel(field, String(v));
    default:
      return String(v);
  }
}

/** The visitor pressed Submit: file the case, show the reference and PIN, tell the brain. */
export async function submitReport(): Promise<Filed | null> {
  const s = useIntake.getState();
  if (!s.track || s.filed) return s.filed;
  const kind = kindOf(s.track);
  const ref = nextRef(kind);
  const pin = pin6();
  const rec = composeRecord(s, ref);
  rec.pin_hash = await hashPin(pin);
  fileCase(rec);
  for (const e of s.evidence) if (e.url && e.type.startsWith("image/")) registerEvidenceUrl(ref, e.name, e.url);
  const filed: Filed = { ref, pin, kind, title: rec.title, routing: rec.routing, priority: rec.priority };
  useIntake.getState().setFiled(filed);
  const label = `${ref}, ${rec.title}${rec.priority ? `, ${priorityInfo(rec.priority)?.label.toLowerCase()} priority` : ""}${rec.routing?.length ? `, to ${rec.routing.map(teamLabel).join(", ")}` : ""}`;
  emitEvent("case.submitted", { ref, pin, kind, label });
  return filed;
}

/** Service and HR: file the note for customer care or HR (the agent's `intake.noted`, or the visitor's button). */
export function fileNote(summary?: string, orderRef?: string): Filed {
  const s0 = useIntake.getState();
  if (s0.filed) return s0.filed;
  if (orderRef && !str(s0.answers.order_ref)) s0.setAnswer("order_ref", orderRef);
  const s = useIntake.getState();
  const track = s.track ?? "service";
  const kind = kindOf(track);
  const ref = nextRef(kind);
  const rec = composeRecord({ ...s, track, review: null }, ref);
  if (summary?.trim()) {
    rec.summary = summary.trim();
    if (rec.service) rec.service.need = summary.trim();
  }
  fileCase(rec);
  const filed: Filed = { ref, kind, title: rec.title, summary: rec.summary };
  useIntake.getState().setFiled(filed);
  emitEvent("case.noted", { ref, kind, label: `${ref}, ${rec.title}` });
  return filed;
}

export { teamLabel };
