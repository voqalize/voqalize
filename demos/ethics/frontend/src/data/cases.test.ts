import { describe, expect, it } from "vitest";
import intake from "../../../data/intake.json";
import { seedCases, renderTokens, formatDate, formatDateTime, SEEDS } from "./cases";
import { UNITS, unitByCode, unitLabel, searchUnits } from "./company";
import type { CaseRecord } from "./types";

type Cond = Record<string, unknown>;
interface Category {
  id: string; short: string; label: string; policy: string; routing: string[];
  default_priority: string; issue_types: string[]; questions: string[];
}
const G = intake as unknown as {
  categories: Category[];
  issue_types: Record<string, string>;
  fields: Record<string, unknown>;
  teams: Record<string, { label: string; note?: string }>;
  reporter_types: { id: string }[];
  priority_rules: { if: Cond; priority: string; reason: string }[];
  routing_rules: { if: Cond; add: string[] }[];
};
const CATS = new Map(G.categories.map((c) => [c.id, c]));
const UNIT_CODES = new Set(UNITS.map((u) => u.code));
const RANK: Record<string, number> = { critical: 0, high: 1, medium: 2, low: 3 };

// Fixed "now": 1 Dec 2026, 09:00 IST.
const NOW = new Date("2026-12-01T03:30:00Z");
const cases = seedCases(NOW);

function holds(cond: Cond, a: Record<string, unknown>, track?: string, category?: string): boolean {
  return Object.entries(cond).every(([k, vals]) => {
    if (k === "track") return (vals as string[]).includes(track ?? "");
    if (k === "category") return (vals as string[]).includes(category ?? "");
    if (k === "amount_at_least") {
      const amts = ["brib_amount", "fraud_amount", "coi_value"].map((f) => a[f]).filter((x): x is number => typeof x === "number");
      return amts.length > 0 && Math.max(...amts) >= (vals as number);
    }
    if (k === "data_count_at_least") return typeof a.data_count === "number" && a.data_count >= (vals as number);
    const ans = a[k];
    if (ans === undefined || ans === null) return false;
    const list = Array.isArray(ans) ? ans : [ans];
    return (vals as string[]).some((v) => list.includes(v));
  });
}

function strings(v: unknown, out: string[] = []): string[] {
  if (typeof v === "string") out.push(v);
  else if (Array.isArray(v)) v.forEach((x) => strings(x, out));
  else if (v && typeof v === "object") Object.values(v).forEach((x) => strings(x, out));
  return out;
}

describe("seed cases", () => {
  it("renders every seed with no tokens left", () => {
    expect(cases).toHaveLength(40);
    for (const c of cases) {
      const left = strings(c).filter((s) => s.includes("{{") || s.includes("}}"));
      expect(left, c.ref).toEqual([]);
      expect(c.received).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00\+05:30$/);
      expect(c.intake.started).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+05:30$/);
      expect(Date.parse(c.intake.started)).toBeLessThan(Date.parse(c.received));
    }
  });

  it("spans 1 to about 75 days, newest first", () => {
    const days = SEEDS.map((s) => (s.received as unknown as { days_ago: number }).days_ago);
    expect(Math.min(...days)).toBe(1);
    expect(Math.max(...days)).toBeLessThanOrEqual(80);
    expect(cases[0].received.startsWith("2026-11-30")).toBe(true);
    for (let i = 1; i < cases.length; i++) expect(Date.parse(cases[i - 1].received)).toBeGreaterThanOrEqual(Date.parse(cases[i].received));
  });

  it("has unique refs with the right prefix per kind, and the 26/4/10 mix", () => {
    const refs = cases.map((c) => c.ref);
    expect(new Set(refs).size).toBe(refs.length);
    const prefix: Record<string, RegExp> = { service: /^CC-61\d{3}$/, hr: /^HRG-13\d{3}$/, ethics: /^SPK-24\d{3}$/ };
    for (const c of cases) expect(c.ref, c.ref).toMatch(prefix[c.kind]);
    const count = (k: string) => cases.filter((c) => c.kind === k).length;
    expect([count("service"), count("hr"), count("ethics")]).toEqual([26, 4, 10]);
  });

  it("references only ids that exist in intake.json and company.json", () => {
    const reporterTypes = new Set(G.reporter_types.map((r) => r.id));
    const allowedAnswerKeys = new Set([...Object.keys(G.fields), "people_none"]);
    for (const c of cases) {
      expect(G.teams[c.assigned_team] ?? c.assigned_team === "hr_ops", c.ref).toBeTruthy();
      expect(reporterTypes.has(c.reporter.relationship), c.ref).toBe(true);
      if (c.unit_code) expect(UNIT_CODES.has(c.unit_code), `${c.ref} ${c.unit_code}`).toBe(true);
      for (const p of c.people ?? []) if (p.unit_code) expect(UNIT_CODES.has(p.unit_code), `${c.ref} ${p.unit_code}`).toBe(true);
      for (const k of Object.keys(c.answers ?? {})) expect(allowedAnswerKeys.has(k), `${c.ref} answers.${k}`).toBe(true);
      for (const t of c.routing ?? []) expect(G.teams[t], `${c.ref} ${t}`).toBeTruthy();
      if (c.service?.store_code) expect(UNIT_CODES.has(c.service.store_code)).toBe(true);
      if (c.hr?.unit_code) expect(UNIT_CODES.has(c.hr.unit_code)).toBe(true);
      const where = (c.answers?.where ?? c.answers?.store ?? c.answers?.hr_unit) as { unit_code?: string } | undefined;
      if (where?.unit_code) expect(UNIT_CODES.has(where.unit_code), c.ref).toBe(true);
      if (c.kind === "ethics") {
        const cat = CATS.get(c.category ?? "");
        expect(cat, c.ref).toBeTruthy();
        for (const it of c.issue_types ?? []) expect(cat!.issue_types, `${c.ref} ${it}`).toContain(it);
        expect(c.answers?.category).toBe(c.category);
      } else {
        expect(c.category).toBeUndefined();
        expect(c.priority).toBeUndefined();
      }
    }
  });

  it("keeps anonymous reporters free of name, email and phone", () => {
    for (const c of cases) {
      if (c.reporter.anonymity === "anonymous") {
        expect(c.reporter.name, c.ref).toBeUndefined();
        expect(c.reporter.email, c.ref).toBeUndefined();
        expect(c.reporter.phone, c.ref).toBeUndefined();
      }
      if (c.kind === "ethics") expect(c.answers?.anonymity, c.ref).toBe(c.reporter.anonymity);
    }
    const anon = cases.filter((c) => c.kind === "ethics").map((c) => c.reporter.anonymity);
    expect(new Set(anon)).toEqual(new Set(["named", "confidential", "anonymous"]));
  });

  it("computes priority, reasons, routing and allegations by the contract rules", () => {
    for (const c of cases.filter((x) => x.kind === "ethics") as CaseRecord[]) {
      const cat = CATS.get(c.category!)!;
      const a = c.answers ?? {};
      const matched = G.priority_rules.filter((r) => holds(r.if, a, c.track, c.category));
      let best = cat.default_priority;
      for (const r of matched) if (RANK[r.priority] < RANK[best]) best = r.priority;
      const reasons = matched.filter((r) => r.priority === best).map((r) => r.reason);
      expect(c.priority, c.ref).toBe(best);
      expect(c.priority_reasons, c.ref).toEqual(reasons.length ? reasons : [`${cat.short} concerns are ${best} by default`]);

      const routing = [...cat.routing];
      for (const r of G.routing_rules) if (holds(r.if, a, c.track, c.category)) for (const t of r.add) if (!routing.includes(t)) routing.push(t);
      expect(c.routing, c.ref).toEqual(routing);
      expect(c.assigned_team).toBe(routing[0]);
      expect(c.routing_note, c.ref).toBe(G.teams[routing[0]].note);

      const its = c.issue_types ?? [];
      expect(c.allegations, c.ref).toHaveLength(Math.max(1, its.length));
      c.allegations!.forEach((al, i) => {
        expect(al.text.startsWith(`${its.length ? G.issue_types[its[i]] : cat.label} — `), c.ref).toBe(true);
        expect(al.category).toBe(c.category);
        expect(al.policy).toBe(cat.policy);
      });
      expect(c.timeline!.length).toBeGreaterThanOrEqual(4);
      expect(c.next_steps!.length).toBeGreaterThanOrEqual(4);
      expect(c.questions!.length).toBeGreaterThanOrEqual(3);
      expect(c.intake.duration_s).toBeGreaterThanOrEqual(300);
      expect(c.intake.duration_s).toBeLessThanOrEqual(1100);
    }
    const prios = new Set(cases.filter((c) => c.kind === "ethics").map((c) => c.priority));
    expect(prios).toEqual(new Set(["critical", "high", "medium"]));
  });

  it("renders when.start/end tokens as ISO dates", () => {
    for (const c of cases) {
      for (const w of [c.when, (c.answers?.when as CaseRecord["when"]) ?? undefined]) {
        if (w?.start) expect(w.start, c.ref).toMatch(/^\d{4}-\d{2}(-\d{2})?$/);
        if (w?.end) expect(w.end, c.ref).toMatch(/^\d{4}-\d{2}(-\d{2})?$/);
      }
    }
  });
});

describe("date helpers", () => {
  it("renders tokens against today in IST", () => {
    // 30 Nov 2026 20:00 UTC is already 1 Dec in IST.
    const late = new Date("2026-11-30T20:00:00Z");
    expect(renderTokens("{{d-1}}", late)).toBe("30 Nov 2026");
    expect(renderTokens("on {{d-0}} and {{m-1}}", late)).toBe("on 01 Dec 2026 and November 2026");
    expect(renderTokens("{{m-12}}", NOW)).toBe("December 2025");
  });
  it("formats dates and datetimes in IST", () => {
    expect(formatDate("2026-11-14")).toBe("14 Nov 2026");
    expect(formatDate("2026-11")).toBe("Nov 2026");
    expect(formatDate("2026-11-14T22:30:00Z")).toBe("15 Nov 2026");
    expect(formatDateTime("2026-11-14T10:42:00+05:30")).toBe("14 Nov 2026, 10:42");
  });
});

describe("company units", () => {
  it("has unique codes and the contract's named units", () => {
    expect(new Set(UNITS.map((u) => u.code)).size).toBe(UNITS.length);
    for (const code of ["CORP-BLR", "FAC-PNY", "FAC-TUP", "WH-BHW", "ECOM", "ST-BLR-07", "ST-MUM-03", "ST-DEL-11", "ST-HYD-02", "ST-CHE-05", "ST-PUN-04", "ST-KOL-02", "ST-AMD-01", "FR-LKO-01", "FR-IDR-02", "JW-TUP-03"])
      expect(unitByCode(code), code).toBeTruthy();
    expect(unitLabel("FAC-PNY")).toBe("Peenya factory · Bengaluru");
  });
  it("searches by code, city, name and PIN", () => {
    expect(searchUnits("jw-tup-03")[0].code).toBe("JW-TUP-03");
    expect(searchUnits("560058")[0].pin).toBe("560058");
    expect(searchUnits("indiranagar")[0].code).toBe("ST-BLR-07");
    expect(searchUnits("pune", ["store"]).map((u) => u.code).sort()).toEqual(["ST-PUN-01", "ST-PUN-04"]);
    expect(searchUnits("peenya factory")[0].code).toBe("FAC-PNY");
  });
});
