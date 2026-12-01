/**
 * The record every part of the demo shares: a seeded past contact, a report filed
 * in this browser, a row in the console and a case report page. Mirrors
 * CONTRACT.md, "CaseRecord"; change both together.
 */
export type Kind = "ethics" | "service" | "hr";
export type Status = "new" | "triaged" | "investigating" | "closed";
export type Priority = "critical" | "high" | "medium" | "low";
export interface CaseRecord {
  ref: string;              // ethics SPK-24nnn, service CC-61nnn, HR HRG-13nnn
  kind: Kind;
  track?: "ethics" | "danger" | "service" | "hr";
  received: string;         // ISO datetime (the loader renders seeds' {days_ago,time} into this)
  status: Status;
  assigned_team: string;    // a team id from intake.json teams, or "customer_care" / "hr_ops"
  title: string;            // neutral, no names
  category?: string;        // intake.json category id (ethics only)
  issue_types?: string[];
  priority?: Priority;      // ethics; service/hr have none
  priority_reasons?: string[];
  unit_code?: string;       // where it happened
  location?: { city?: string; state?: string; pin?: string; note?: string };
  reporter: {
    relationship: string;   // reporter_types id
    anonymity: "named" | "confidential" | "anonymous";
    name?: string; email?: string; phone?: string;   // only when named/confidential, typed by the visitor
  };
  summary: string;          // executive summary (service/hr: what they need, 1-2 sentences)
  allegations?: { text: string; category: string; policy: string }[];
  timeline?: { when: string; what: string }[];
  people?: { kind: "subject" | "witness" | "affected"; role: string; name?: string; unit_code?: string; note?: string }[];
  evidence?: { name: string; size: number; type: string; note?: string }[];
  evidence_described?: string;   // evidence that exists but was not uploaded
  triage?: string[];        // why it is genuine: specificity, corroboration signals
  routing?: string[];       // team ids, in order
  routing_note?: string;
  next_steps?: string[];
  questions?: string[];     // for the investigation
  statements?: string[];    // verbatim
  answers?: Record<string, unknown>;  // raw intake field values by field id
  when?: { kind: "date" | "period" | "ongoing" | "unsure"; start?: string; end?: string; note?: string };
  service?: { need: string; order_ref?: string; store_code?: string };   // service only
  hr?: { topic: string; unit_code?: string };                            // hr only
  intake: { language: "en" | "hi"; duration_s: number; channel: "voice" | "web"; started: string };
  tags?: string[];
  activity?: { when: string; who: string; what: string }[];   // console history (seeds; a filed case gets "Received")
  pin_hash?: string;        // never the PIN itself
  filed_here?: boolean;     // filed in this browser
}
