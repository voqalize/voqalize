/**
 * The performers, run through the same `Moves` runtime the call uses, on the
 * intake store with no page drawn (rings on nothing are skipped): each move
 * changes exactly what a click would, refuses unknown ids with the offered
 * ones, and none of them can press Submit or fill the reporter's contact.
 */
import { beforeEach, describe, expect, it } from "vitest";
import { useIntake } from "../intake/store";
import { bindRouter, moves } from "./host";
import "./performers";

let path = "/speak-up";
bindRouter((to) => (path = to.split("?")[0]!), () => path);

let n = 0;
async function run(id: string, args: unknown) {
  n += 1;
  const r = await moves.run(id, args, `t-${n}`);
  return r!;
}
const state = () => useIntake.getState();

beforeEach(() => {
  path = "/speak-up";
  state().reset();
});

describe("the intake performers", () => {
  it("opens the workspace for a track and its first step", async () => {
    const r = await run("intake.begin", { track: "ethics" });
    expect(r.outcome).not.toBe("refused");
    expect(state().track).toBe("ethics");
    expect(state().step).toBe("description");
  });

  it("refuses a track that does not exist, with the tracks", async () => {
    const r = await run("intake.begin", { track: "complaint" });
    expect(r.outcome).toBe("refused");
  });

  it("writes text, a category, choices, a date, a place and a person as clicks would", async () => {
    await run("intake.text", { field: "description", text: "He sends messages late at night.", mode: "replace" });
    expect(state().track).toBe("ethics");
    await run("intake.text", { field: "description", text: "It started in September", mode: "append" });
    expect(state().answers.description).toBe("He sends messages late at night. It started in September");
    await run("intake.category", { category: "posh" });
    expect(state().answers.category).toBe("posh");
    expect(state().answers.issue_types).toEqual(["sexual_harassment"]);
    await run("intake.choose", { field: "posh_nature", options: ["verbal", "online"] });
    expect(state().answers.posh_nature).toEqual(["verbal", "online"]);
    expect(state().step).toBe("posh_nature");
    expect(state().filledBy.posh_nature).toBe("agent");
    await run("intake.when", { kind: "period", start: "2026-09", end: "2026-11" });
    expect(state().answers.when).toEqual({ kind: "period", start: "2026-09", end: "2026-11" });
    await run("intake.where", { unit_code: "FAC-PNY", note: "line 4" });
    expect(state().answers.where).toMatchObject({ unit_code: "FAC-PNY", note: "line 4" });
    await run("intake.person", { kind: "subject", role: "Line supervisor", name: "Ravi" });
    await run("intake.person", { kind: "subject", role: "Line supervisor", name: "Ravi", note: "night shift" });
    const people = state().answers.people as { note?: string }[];
    expect(people).toHaveLength(1);
    expect(people[0]!.note).toBe("night shift");
  }, 60_000);

  it("refuses an option, a field or a unit that does not exist, offering what does", async () => {
    await run("intake.category", { category: "bribery" });
    const bad = await run("intake.choose", { field: "brib_form", options: ["bitcoin"] });
    expect(bad.outcome).toBe("refused");
    expect(JSON.stringify(bad.refused)).toContain("cash");
    const unit = await run("intake.where", { unit_code: "FAC-XYZ" });
    expect(unit.outcome).toBe("refused");
    const other = await run("intake.choose", { field: "posh_nature", options: ["verbal"] });
    expect(other.outcome).toBe("refused");
    expect(state().answers.brib_form).toBeUndefined();
  });

  it("sets an amount in whole rupees", async () => {
    await run("intake.category", { category: "bribery" });
    await run("intake.number", { field: "brib_amount", value: 150000, approx: true });
    expect(state().answers.brib_amount).toBe(150000);
    expect(state().approx.brib_amount).toBe(true);
  });

  it("picks anonymity but never fills the contact", async () => {
    await run("intake.anonymity", { mode: "named" });
    expect(state().answers.anonymity).toBe("named");
    expect(state().contact).toEqual({ name: "", email: "", phone: "" });
  });

  it("writes the review but leaves Submit to the visitor", async () => {
    await run("intake.begin", { track: "ethics" });
    const r = await run("intake.review", { title: "T", summary: "S.", timeline: ["Oct 2026 | x"], triage: ["y"], next_steps: ["z"], questions: ["q"] });
    expect(r.outcome).not.toBe("refused");
    expect(state().review?.title).toBe("T");
    expect(state().step).toBe("review");
    expect(state().filed).toBeNull();
  });

  it("files a customer-care note and refuses a review on that track", async () => {
    await run("intake.begin", { track: "service" });
    await run("intake.choose", { field: "service_kind", options: ["delayed"] });
    const review = await run("intake.review", { title: "T", summary: "S", timeline: [], triage: [], next_steps: [], questions: [] });
    expect(review.outcome).toBe("refused");
    await run("intake.noted", { summary: "Order is late.", order_ref: "SUT-4471920" });
    expect(state().filed?.ref).toMatch(/^CC-\d+/);
    expect(state().answers.order_ref).toBe("SUT-4471920");
  });

  it("refuses a step the track does not have, offering its steps", async () => {
    await run("intake.begin", { track: "hr" });
    const r = await run("intake.step", { step: "evidence" });
    expect(r.outcome).toBe("refused");
    expect(JSON.stringify(r.refused)).toContain("hr_kind");
  });

  it("takes a declined answer, 'no one else' and evidence described, as the brain sends them", async () => {
    await run("intake.begin", { track: "ethics" });
    await run("intake.category", { category: "bribery" });
    const r = await run("intake.choose", { field: "brib_form", options: ["prefer_not_to_say"] });
    expect(r.outcome).not.toBe("refused");
    expect(state().answers.brib_form).toEqual(["prefer_not_to_say"]);
    await run("intake.choose", { field: "people", options: ["none"] });
    expect(state().answers.people_none).toBe(true);
    await run("intake.text", { field: "evidence_note", text: "The PO copies are in the purchase drive.", mode: "replace" });
    expect(state().evidenceNote).toBe("The PO copies are in the purchase drive.");
  }, 60000);
});
