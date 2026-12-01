import { beforeEach, describe, expect, it } from "vitest";
import { groupIN, inrWords, whenLabel } from "./format";
import { composeRecord, kindOf } from "./report";
import { useIntake } from "./store";

const s = () => useIntake.getState();
beforeEach(() => {
  s().reset();
  sessionStorage.clear();
});

describe("Indian formats", () => {
  it("groups and words rupees the Indian way", () => {
    expect(groupIN(150000)).toBe("1,50,000");
    expect(groupIN(12500000)).toBe("1,25,00,000");
    expect(inrWords(150000)).toBe("1.5 lakh");
    expect(inrWords(12500000)).toBe("1.25 crore");
    expect(inrWords(15000)).toBe("15 thousand");
    expect(whenLabel({ kind: "period", start: "2026-09", end: "2026-11" })).toBe("September 2026 to November 2026");
    expect(whenLabel({ kind: "date", start: "2026-10-12" })).toBe("On 12 Oct 2026");
  });
});

describe("the workspace store", () => {
  it("keeps what was filled when the track switches, and steps through the visible steps", () => {
    s().begin("ethics");
    s().setAnswer("description", "x");
    s().setCategory("safety");
    s().begin("danger");
    expect(s().answers.description).toBe("x");
    s().openStep("category");
    s().next();
    expect(s().step).toBe("relationship");
    s().back();
    expect(s().step).toBe("category");
  });

  it("keeps the report in sessionStorage, never the typed contact, and marks files to add again", async () => {
    s().begin("ethics");
    s().setAnonymity("named");
    s().setContact({ name: "Asha", email: "asha@example.com" });
    s().addFiles([new File(["x"], "photo.png", { type: "image/png" })]);
    const saved = sessionStorage.getItem("ethics-intake-v1") ?? "";
    expect(saved).toContain("photo.png");
    expect(saved).not.toContain("Asha");
    expect(saved).not.toContain("blob:");
    await useIntake.persist.rehydrate();
    expect(s().evidence[0]?.lost).toBe(true);
  });

  it("a fully anonymous choice drops a typed contact from the page too", () => {
    s().setAnonymity("confidential");
    s().setContact({ name: "Asha" });
    s().setAnonymity("anonymous");
    expect(s().contact.name).toBe("");
  });
});

describe("the record a report becomes", () => {
  it("carries priority, routing, allegations and only the contact the visitor typed", () => {
    s().begin("ethics");
    s().setAnswer("description", "My manager asked for ₹50,000 to clear the vendor bill.");
    s().setCategory("bribery", ["kickbacks"]);
    s().setAnswer("brib_official", "yes");
    s().setAnswer("relationship", "vendor");
    s().setAnonymity("confidential");
    s().setContact({ name: "R. Kumar", phone: "98450 00000" });
    s().setAnswer("where", { unit_code: "CORP-BLR" });
    const rec = composeRecord(s(), "SPK-24999");
    expect(rec.kind).toBe("ethics");
    expect(rec.priority).toBe("high");
    expect(rec.routing).toEqual(["internal_audit", "audit_committee", "legal", "supplier_compliance"]);
    expect(rec.allegations?.[0]?.text).toMatch(/^Kickbacks — /);
    expect(rec.reporter).toMatchObject({ relationship: "vendor", anonymity: "confidential", name: "R. Kumar", phone: "98450 00000" });
    expect(rec.unit_code).toBe("CORP-BLR");
    expect(rec.intake.channel).toBe("web");
  });

  it("files a customer-care note with no priority", () => {
    s().begin("service");
    s().setAnswer("service_kind", "delayed");
    const rec = composeRecord(s(), "CC-61999");
    expect(kindOf("service")).toBe("service");
    expect(rec.priority).toBeUndefined();
    expect(rec.assigned_team).toBe("customer_care");
  });
});
