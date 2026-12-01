import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { CATEGORIES, FIELDS, TRACKS, type Track, allStepsOf, trackForStep } from "./graph";
import { allegationsOf, isAnswered, missingRequired, openFields, priorityOf, readyForReview, routingOf, visibleSteps } from "./rules";

const base = {
  description: "My supervisor makes remarks.",
  relationship: "employee_factory",
  anonymity: "anonymous",
  when: { kind: "period", start: "2026-09", end: "2026-11" },
  where: { unit_code: "FAC-PNY" },
  people: [{ kind: "subject", role: "Line supervisor" }],
  how_known: "saw",
  reported_before: "no",
};

describe("the intake graph", () => {
  it("names a field for every step of every track and every category question", () => {
    for (const t of Object.keys(TRACKS) as Track[]) for (const s of allStepsOf(t)) expect(FIELDS[s], `${t}: ${s}`).toBeTruthy();
    for (const c of CATEGORIES) for (const q of c.questions) expect(FIELDS[q], `${c.id}: ${q}`).toBeTruthy();
  });

  it("gives every choice field its options, resolved from options_from too", () => {
    for (const f of Object.values(FIELDS)) if (f.step === "choice" || f.step === "multi") expect(f.options.length, f.id).toBeGreaterThan(1);
    expect(FIELDS.relationship!.options.map((o) => o.id)).toContain("vendor");
    expect(FIELDS.anonymity!.options.map((o) => o.id)).toEqual(["named", "confidential", "anonymous"]);
  });

  it("finds the track for a step made before a workspace is open", () => {
    expect(trackForStep("posh_nature")).toBe("ethics");
    expect(trackForStep("service_kind")).toBe("service");
    expect(trackForStep("hr_unit")).toBe("hr");
    expect(trackForStep("reported_outcome")).toBe("ethics");
  });
});

describe("the rules", () => {
  it("puts the chosen category's questions in place of @category", () => {
    expect(visibleSteps("ethics", {})).not.toContain("posh_role");
    const s = visibleSteps("ethics", { category: "posh" });
    expect(s.slice(4, 10)).toEqual(CATEGORIES.find((c) => c.id === "posh")!.questions);
  });

  it("drops how_known for the affected person and retaliation_fear for a retaliation case", () => {
    expect(visibleSteps("ethics", { category: "posh", posh_role: "affected" })).not.toContain("how_known");
    expect(visibleSteps("ethics", { category: "posh", posh_role: "witness" })).toContain("how_known");
    expect(visibleSteps("ethics", { category: "retaliation" })).not.toContain("retaliation_fear");
  });

  it("counts no one else and an unsure date as answers", () => {
    expect(isAnswered("people", { people: [], people_none: true })).toBe(true);
    expect(isAnswered("people", { people: [] })).toBe(false);
    expect(isAnswered("when", { when: { kind: "unsure" } })).toBe(true);
    expect(isAnswered("brib_amount", { brib_amount: 0 })).toBe(true);
  });

  it("is ready for review once every visible required field is answered", () => {
    const a = { ...base, category: "posh", issue_types: ["sexual_harassment"], posh_role: "affected", posh_relation: "manager", posh_nature: ["verbal"], safe_now: "yes" };
    expect(missingRequired("ethics", a)).toEqual([]);
    expect(readyForReview("ethics", a)).toBe(true);
    expect(readyForReview("service", { service_kind: "delayed" })).toBe(false);
    expect(openFields("ethics", a)).toEqual(["posh_frequency", "interim_relief", "evidence", "retaliation_fear", "outcome"]);
  });

  it("takes the highest priority and its reasons", () => {
    const a = { ...base, category: "bribery", brib_official: "yes", brib_amount: 1500000 };
    expect(priorityOf("ethics", a)).toEqual({ priority: "high", reasons: ["A government official is involved", "Value of ₹10 lakh or more"] });
    expect(priorityOf("ethics", { category: "conduct" })).toEqual({ priority: "low", reasons: ["Code of conduct concerns are low by default"] });
    expect(priorityOf("danger", {}).priority).toBe("critical");
    expect(priorityOf("ethics", {}).priority).toBeNull();
    expect(priorityOf("service", { service_kind: "delayed" }).priority).toBeNull();
  });

  it("routes by the category then the matching rules, without repeats", () => {
    expect(routingOf("ethics", { category: "posh", relationship: "customer" }).routing).toEqual(["ic", "hr_head"]);
    expect(routingOf("danger", { category: "safety", safety_injury: "serious" }).routing).toEqual(["ehs", "hr_head"]);
    expect(routingOf("ethics", { category: "posh" }).note).toMatch(/POSH Act/);
  });

  it("writes one allegation per issue type", () => {
    const a = allegationsOf({ category: "bribery", issue_types: ["kickbacks", "gifts"] }, "Kickbacks on fabric orders");
    expect(a.map((x) => x.text)).toEqual(["Kickbacks — Kickbacks on fabric orders", "Gifts and hospitality — Kickbacks on fabric orders"]);
    expect(a[0]!.policy).toMatch(/Anti-Bribery/);
  });
});

// The brain's half writes these (backend/intake.py write_cases()); both halves must agree.
const here = dirname(fileURLToPath(import.meta.url));
const casesFile = join(here, "../../../data/rules_cases.json");
interface RuleCase {
  name: string;
  track: Track;
  answers: Record<string, unknown>;
  steps?: string[];
  missing?: string[];
  next?: string[];
  ready?: boolean;
  priority?: string | null;
  priority_reasons?: string[];
  routing?: string[];
  routing_note?: string | null;
}
const shared: RuleCase[] = existsSync(casesFile) ? (JSON.parse(readFileSync(casesFile, "utf8")) as { cases: RuleCase[] }).cases : [];

describe.skipIf(!shared.length)("the brain's rule cases (data/rules_cases.json)", () => {
  it.each(shared.map((c) => [c.name, c] as const))("%s", (_name, c) => {
    if (c.steps) expect(visibleSteps(c.track, c.answers)).toEqual(c.steps);
    if (c.missing) expect(missingRequired(c.track, c.answers)).toEqual(c.missing);
    if (c.next) expect(openFields(c.track, c.answers)).toEqual(c.next);
    if (c.ready !== undefined) expect(readyForReview(c.track, c.answers)).toBe(c.ready);
    const p = priorityOf(c.track, c.answers);
    if (c.priority !== undefined) expect(p.priority).toBe(c.priority);
    if (c.priority_reasons) expect(p.reasons).toEqual(c.priority_reasons);
    const r = routingOf(c.track, c.answers);
    if (c.routing) expect(r.routing).toEqual(c.routing);
    if (c.routing_note !== undefined) expect(r.note ?? null).toBe(c.routing_note);
  });
});
