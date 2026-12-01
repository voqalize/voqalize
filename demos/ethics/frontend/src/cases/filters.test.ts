import { describe, expect, it } from "vitest";
import type { CaseRecord } from "../data/types";
import {
  EMPTY_FILTERS,
  activeFilterCount,
  applyFilters,
  byCategory,
  byWeek,
  computeKpis,
  istDay,
  median,
  mergeCases,
  nextRefFrom,
  segmentCounts,
  unitKindOf,
} from "./filters";
import { fmtDate, inr } from "./labels";
import { sha256Hex } from "./sha256";

const NOW = Date.parse("2026-12-01T06:30:00Z"); // 12:00 IST
const ago = (d: number) => new Date(NOW - d * 86_400_000).toISOString();

function rec(p: Partial<CaseRecord> & { ref: string }): CaseRecord {
  return {
    kind: "service",
    received: ago(1),
    status: "closed",
    assigned_team: "customer_care",
    title: "Order not delivered",
    reporter: { relationship: "customer", anonymity: "named" },
    summary: "Wants an update on a delayed order.",
    intake: { language: "en", duration_s: 90, channel: "voice", started: ago(1) },
    ...p,
  };
}

const LIST: CaseRecord[] = [
  rec({ ref: "CC-61001", received: ago(2), unit_code: "ECOM", service: { need: "refund", order_ref: "SUT-88231" } }),
  rec({ ref: "CC-61002", received: ago(40), unit_code: "ST-BLR-07", location: { city: "Bengaluru" } }),
  rec({ ref: "HRG-13001", kind: "hr", received: ago(5), assigned_team: "hr_ops", reporter: { relationship: "employee_store", anonymity: "named" }, intake: { language: "hi", duration_s: 150, channel: "voice", started: ago(5) } }),
  rec({
    ref: "SPK-24001",
    kind: "ethics",
    received: ago(3),
    status: "new",
    priority: "critical",
    category: "safety",
    assigned_team: "ehs",
    title: "Locked fire exit on the cutting floor",
    unit_code: "FAC-PNY",
    location: { city: "Bengaluru" },
    reporter: { relationship: "employee_factory", anonymity: "anonymous" },
    evidence: [{ name: "exit.jpg", size: 120_000, type: "image/jpeg" }],
    tags: ["fire-safety"],
    intake: { language: "en", duration_s: 420, channel: "voice", started: ago(3) },
  }),
  rec({
    ref: "SPK-24002",
    kind: "ethics",
    received: ago(10),
    status: "investigating",
    priority: "medium",
    category: "bribery",
    assigned_team: "internal_audit",
    title: "Kickback on a fabric purchase order",
    unit_code: "VN-04",
    reporter: { relationship: "vendor", anonymity: "confidential", name: "R. Iyer" },
    tags: ["procurement"],
    intake: { language: "en", duration_s: 600, channel: "voice", started: ago(10) },
  }),
  rec({
    ref: "SPK-24003",
    kind: "ethics",
    received: ago(20),
    status: "closed",
    priority: "high",
    category: "posh",
    assigned_team: "ic",
    title: "Repeated remarks by a store manager",
    unit_code: "ST-MUM-03",
    location: { city: "Mumbai" },
    reporter: { relationship: "employee_store", anonymity: "anonymous" },
    evidence_described: "Screenshots of messages, not uploaded",
    intake: { language: "hi", duration_s: 540, channel: "voice", started: ago(20) },
  }),
];

describe("segments and filters", () => {
  it("defaults to ethics cases, newest first", () => {
    expect(applyFilters(LIST, EMPTY_FILTERS).map((c) => c.ref)).toEqual(["SPK-24001", "SPK-24002", "SPK-24003"]);
  });

  it("counts each segment under the current filters", () => {
    expect(segmentCounts(LIST, EMPTY_FILTERS)).toEqual({ ethics: 3, service: 2, hr: 1, all: 6 });
    const f = { ...EMPTY_FILTERS, cities: ["Bengaluru"] };
    expect(segmentCounts(LIST, f)).toEqual({ ethics: 1, service: 1, hr: 0, all: 2 });
  });

  it("filters by priority, status, category, anonymity and unit kind", () => {
    const f = EMPTY_FILTERS;
    expect(applyFilters(LIST, { ...f, priorities: ["critical", "high"] }).map((c) => c.ref)).toEqual(["SPK-24001", "SPK-24003"]);
    expect(applyFilters(LIST, { ...f, statuses: ["investigating"] }).map((c) => c.ref)).toEqual(["SPK-24002"]);
    expect(applyFilters(LIST, { ...f, categories: ["posh"] }).map((c) => c.ref)).toEqual(["SPK-24003"]);
    expect(applyFilters(LIST, { ...f, anonymity: ["anonymous"] }).map((c) => c.ref)).toEqual(["SPK-24001", "SPK-24003"]);
    expect(applyFilters(LIST, { ...f, unitKinds: ["vendor"] }).map((c) => c.ref)).toEqual(["SPK-24002"]);
    expect(applyFilters(LIST, { ...f, segment: "all", unitKinds: ["store"] }).map((c) => c.ref)).toEqual(["SPK-24003", "CC-61002"]);
  });

  it("treats described evidence as evidence", () => {
    expect(applyFilters(LIST, { ...EMPTY_FILTERS, evidence: "yes" }).map((c) => c.ref)).toEqual(["SPK-24001", "SPK-24003"]);
    expect(applyFilters(LIST, { ...EMPTY_FILTERS, evidence: "no" }).map((c) => c.ref)).toEqual(["SPK-24002"]);
  });

  it("filters by IST date range, inclusive", () => {
    const f = { ...EMPTY_FILTERS, segment: "all" as const, from: istDay(ago(10)), to: istDay(ago(3)) };
    expect(applyFilters(LIST, f).map((c) => c.ref)).toEqual(["SPK-24001", "HRG-13001", "SPK-24002"]);
  });

  it("requires every chosen tag", () => {
    expect(applyFilters(LIST, { ...EMPTY_FILTERS, tags: ["procurement"] }).map((c) => c.ref)).toEqual(["SPK-24002"]);
    expect(applyFilters(LIST, { ...EMPTY_FILTERS, tags: ["procurement", "fire-safety"] })).toEqual([]);
  });

  it("searches ref, title, order ref and category words; every word must match", () => {
    const all = { ...EMPTY_FILTERS, segment: "all" as const };
    expect(applyFilters(LIST, { ...all, q: "spk-24002" }).map((c) => c.ref)).toEqual(["SPK-24002"]);
    expect(applyFilters(LIST, { ...all, q: "SUT-88231" }).map((c) => c.ref)).toEqual(["CC-61001"]);
    expect(applyFilters(LIST, { ...all, q: "fire exit" }).map((c) => c.ref)).toEqual(["SPK-24001"]);
    expect(applyFilters(LIST, { ...all, q: "sexual harassment" }).map((c) => c.ref)).toEqual(["SPK-24003"]);
    expect(applyFilters(LIST, { ...all, q: "fire bribe" })).toEqual([]);
  });

  it("does not match a named reporter's name in search for anonymous filters", () => {
    // Names are never searchable: an officer cannot find a reporter by typing their name.
    expect(applyFilters(LIST, { ...EMPTY_FILTERS, q: "Iyer" })).toEqual([]);
  });

  it("counts active filters", () => {
    expect(activeFilterCount(EMPTY_FILTERS)).toBe(0);
    expect(activeFilterCount({ ...EMPTY_FILTERS, priorities: ["high"], evidence: "yes", from: "2026-11-01" })).toBe(3);
  });
});

describe("sort", () => {
  it("sorts by priority, ties newest first", () => {
    const f = { ...EMPTY_FILTERS, sort: "priority" as const, dir: "desc" as const };
    expect(applyFilters(LIST, f).map((c) => c.ref)).toEqual(["SPK-24001", "SPK-24003", "SPK-24002"]);
    expect(applyFilters(LIST, { ...f, dir: "asc" }).map((c) => c.ref)).toEqual(["SPK-24002", "SPK-24003", "SPK-24001"]);
  });
  it("sorts by status in workflow order", () => {
    const f = { ...EMPTY_FILTERS, sort: "status" as const, dir: "asc" as const };
    expect(applyFilters(LIST, f).map((c) => c.status)).toEqual(["new", "investigating", "closed"]);
  });
  it("sorts by received oldest first", () => {
    const f = { ...EMPTY_FILTERS, dir: "asc" as const };
    expect(applyFilters(LIST, f).map((c) => c.ref)).toEqual(["SPK-24003", "SPK-24002", "SPK-24001"]);
  });
});

describe("KPIs and charts", () => {
  it("computes last-30-day figures and open critical", () => {
    const k = computeKpis(LIST, NOW);
    expect(k.contacts).toBe(5);
    expect(k.contactsPrev).toBe(1);
    expect(k.ethics).toBe(3);
    expect(k.service).toBe(1);
    expect(k.hr).toBe(1);
    expect(k.ethicsShare).toBe(60);
    expect(k.criticalOpen).toBe(1);
    expect(k.openEthics).toBe(2);
    expect(k.medianIntakeS).toBe(420);
    expect(k.medianEthicsIntakeS).toBe(540);
  });
  it("medians", () => {
    expect(median([])).toBe(0);
    expect(median([3, 1, 2])).toBe(2);
    expect(median([4, 1, 2, 3])).toBe(2.5);
  });
  it("groups ethics by category, largest first", () => {
    expect(byCategory([...LIST, rec({ ref: "SPK-24009", kind: "ethics", category: "posh" })])).toEqual([
      { id: "posh", n: 2 },
      { id: "bribery", n: 1 },
      { id: "safety", n: 1 },
    ]);
  });
  it("buckets contacts by week with the current week last", () => {
    const w = byWeek(LIST, 8, NOW);
    expect(w).toHaveLength(8);
    const total = w.reduce((t, b) => t + b.ethics + b.service + b.hr, 0);
    expect(total).toBe(6);
    expect(w[w.length - 1].start).toBeLessThanOrEqual(NOW);
    expect(NOW - w[w.length - 1].start).toBeLessThan(7 * 86_400_000);
  });
});

describe("references, merging and formats", () => {
  it("next ref is the highest number plus one, per prefix", () => {
    const refs = LIST.map((c) => c.ref);
    expect(nextRefFrom(refs, "ethics")).toBe("SPK-24004");
    expect(nextRefFrom(refs, "service")).toBe("CC-61003");
    expect(nextRefFrom(refs, "hr")).toBe("HRG-13002");
    expect(nextRefFrom([], "ethics")).toBe("SPK-24001");
  });
  it("merges filed records over seeds, marks them and sorts newest first", () => {
    const filed = [rec({ ref: "SPK-24010", kind: "ethics", received: ago(0) })];
    const m = mergeCases(LIST, filed);
    expect(m[0].ref).toBe("SPK-24010");
    expect(m[0].filed_here).toBe(true);
    expect(m).toHaveLength(7);
  });
  it("unit kinds come from the code prefix", () => {
    expect(unitKindOf("ST-BLR-07")).toBe("store");
    expect(unitKindOf("FAC-TUP")).toBe("factory");
    expect(unitKindOf("JW-TUP-03")).toBe("jobwork");
    expect(unitKindOf("XYZ")).toBeUndefined();
  });
  it("formats Indian rupees and DD MMM YYYY in IST", () => {
    expect(inr(150000)).toBe("₹1,50,000");
    expect(fmtDate("2026-11-13T20:00:00Z")).toBe("14 Nov 2026");
  });
  it("the pure-JS SHA-256 matches the standard digest", () => {
    expect(sha256Hex("123456")).toBe("8d969eef6ecad3c29a3a629280e686cf0c3f5d5a86aff3ca12020c923adc6c92");
    expect(sha256Hex("")).toBe("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855");
  });
});
