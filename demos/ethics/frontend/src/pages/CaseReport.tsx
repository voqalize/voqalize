/**
 * `/cases/case?ref=<ref>`: the case report the investigating officer works
 * from. A genuine case gets the full document (summary, allegations, timeline,
 * people, evidence, reporter per anonymity, triage, risk, routing, next steps,
 * questions, statements, the intake record and activity). A redirected
 * customer-care contact or an HR grievance gets a short record. `/cases/<ref>`
 * moves to the query form. Print / Save as PDF uses a clean A4 stylesheet.
 */
import { ArrowLeft, Eye, EyeOff, FileImage, FileText, FileVideo, File as FileIcon, Lock, Printer } from "lucide-react";
import { useEffect, useState } from "react";
import { Link, Navigate, useParams, useSearchParams } from "react-router-dom";
import { formatDate } from "../data/cases";
import { unitByCode, unitKindLabel } from "../data/company";
import type { CaseRecord, Status } from "../data/types";
import { CategoryChip, FiledHere, PriorityBadge, StatusPill } from "../cases/Badges";
import {
  FIELDS,
  STATUSES,
  STATUS_LABEL,
  anonymityLabel,
  answerText,
  categoryLabel,
  categoryOf,
  fieldLabel,
  fmtBytes,
  fmtDate,
  fmtDateTime,
  fmtDuration,
  issueLabel,
  personKindLabel,
  priorityInfo,
  reporterLabel,
  teamLabel,
  teamNote,
  whenKindLabel,
} from "../cases/labels";
import { OFFICER, caseByRef, evidenceUrl, updateStatus, useCases } from "../cases/store";
import "../styles/cases.css";
import "../styles/report.css";

const isIso = (s: string) => /^\d{4}-\d{2}-\d{2}T/.test(s);
const showWhen = (s: string) => (isIso(s) ? fmtDateTime(s) : s);

/** SLA days per priority (intake.json `priorities[].sla`): critical in 24 hours, others in working days. */
const SLA_DAYS: Record<string, { n: number; working: boolean }> = {
  critical: { n: 1, working: false },
  high: { n: 2, working: true },
  medium: { n: 5, working: true },
  low: { n: 10, working: true },
};
function dueBy(c: CaseRecord): number | null {
  const s = c.priority ? SLA_DAYS[c.priority] : undefined;
  if (!s) return null;
  let t = Date.parse(c.received);
  if (!s.working) return t + s.n * 86_400_000;
  let left = s.n;
  while (left > 0) {
    t += 86_400_000;
    const dow = new Date(t + 5.5 * 3600_000).getUTCDay();
    if (dow !== 0 && dow !== 6) left -= 1;
  }
  return t;
}
function SlaLine({ c }: { c: CaseRecord }) {
  const due = dueBy(c);
  const info = priorityInfo(c.priority);
  if (!due || !info) return null;
  if (c.status !== "new") return (
      <span className="rp-sla rp-sla-met">
        {info.sla}. Met: now {STATUS_LABEL[c.status].toLowerCase()}.
      </span>
    );
  const diff = due - Date.now();
  const days = Math.ceil(Math.abs(diff) / 86_400_000);
  if (diff < 0)
    return (
      <span className="rp-sla rp-sla-over">
        {info.sla}. Overdue by {days} {days === 1 ? "day" : "days"} (due {fmtDateTime(new Date(due).toISOString())}).
      </span>
    );
  const hours = Math.round(diff / 3_600_000);
  return (
    <span className="rp-sla">
      {info.sla}. Due {fmtDateTime(new Date(due).toISOString())}, in {hours < 48 ? `${hours} hours` : `${days} days`}.
    </span>
  );
}

function whereText(c: CaseRecord): { main: string; sub: string } {
  const u = unitByCode(c.unit_code);
  const loc = c.location;
  const place = [loc?.city ?? u?.city, loc?.state ?? u?.state, loc?.pin ?? u?.pin].filter(Boolean).join(", ");
  if (u) return { main: `${u.name} (${u.code})`, sub: [unitKindLabel(u.kind), u.address, place, loc?.note].filter(Boolean).join(" · ") };
  return { main: c.unit_code ?? (loc?.city || "Not given"), sub: [place, loc?.note].filter(Boolean).join(" · ") };
}

function whenText(c: CaseRecord): string {
  const w = c.when;
  if (!w) return "";
  const d = (s?: string) => (s ? formatDate(s) : "");
  if (w.kind === "date") return [d(w.start), w.note].filter(Boolean).join(". ");
  if (w.kind === "period") return [`${d(w.start) || "?"} to ${d(w.end) || "now"}`, w.note].filter(Boolean).join(". ");
  if (w.kind === "ongoing") return [`Ongoing${w.start ? ` since ${d(w.start)}` : ""}`, w.note].filter(Boolean).join(". ");
  return [whenKindLabel(w.kind), w.note].filter(Boolean).join(". ");
}

function EvIcon({ type }: { type: string }) {
  if (type.startsWith("image/")) return <FileImage size={18} aria-hidden />;
  if (type.startsWith("video/")) return <FileVideo size={18} aria-hidden />;
  if (type.includes("pdf") || type.startsWith("text/")) return <FileText size={18} aria-hidden />;
  return <FileIcon size={18} aria-hidden />;
}
const typeShort = (t: string) => {
  const m: Record<string, string> = { "application/pdf": "PDF", "image/jpeg": "JPEG image", "image/png": "PNG image", "audio/mpeg": "MP3 audio", "video/mp4": "MP4 video" };
  return m[t] ?? (t.split("/")[1]?.toUpperCase() || t);
};

const slug = (t: string) => t.toLowerCase().replace(/[^a-z]+/g, "-").replace(/^-|-$/g, "");
const ANON_SHORT: Record<string, string> = { named: "Named", confidential: "Confidential to the Ethics Office", anonymous: "Fully anonymous" };

function Section({ n, title, children, className }: { n?: number; title: string; children: React.ReactNode; className?: string }) {
  return (
    <section className={`rp-sec${className ? ` ${className}` : ""}`} id={`s-${slug(title)}`}>
      <h2>
        {n ? <span className="rp-n">{n}.</span> : null}
        {title}
      </h2>
      {children}
    </section>
  );
}

function Reporter({ c }: { c: CaseRecord }) {
  const [shown, setShown] = useState(false);
  const r = c.reporter;
  const rel = reporterLabel(r.relationship);
  if (r.anonymity === "anonymous")
    return (
      <div className="rp-reporter">
        <p>
          <b>Anonymous reporter.</b> {rel}. Follows up with the case reference and PIN; the Ethics Office cannot contact the
          reporter directly. Do not attempt to identify them.
        </p>
      </div>
    );
  const details = [r.name, r.email, r.phone].filter(Boolean);
  if (r.anonymity === "confidential")
    return (
      <div className="rp-reporter">
        <p>
          <b>Confidential.</b> {rel}. Known to the Ethics Office only; investigators work from this report without the
          reporter's name.
        </p>
        {details.length ? (
          <div className="rp-reveal">
            {shown ? (
              <dl className="rp-kv rp-kv-tight">
                {r.name ? (<><dt>Name</dt><dd>{r.name}</dd></>) : null}
                {r.email ? (<><dt>Email</dt><dd>{r.email}</dd></>) : null}
                {r.phone ? (<><dt>Phone</dt><dd>{r.phone}</dd></>) : null}
              </dl>
            ) : (
              <p className="rp-masked" aria-label="Reporter details hidden">
                <Lock size={13} aria-hidden /> ••••••••• · ••••••@•••••• · +91 ••••• •••••
              </p>
            )}
            <button type="button" className="cx-btn rp-noprint" onClick={() => setShown((v) => !v)}>
              {shown ? <EyeOff size={14} aria-hidden /> : <Eye size={14} aria-hidden />}
              {shown ? "Hide details" : "Reveal to Ethics Office"}
            </button>
          </div>
        ) : null}
      </div>
    );
  return (
    <div className="rp-reporter">
      <p>
        <b>Named.</b> {rel}. Agreed to share their name with the Ethics Office and the investigators; never shared with the
        people reported.
      </p>
      {details.length ? (
        <dl className="rp-kv rp-kv-tight">
          {r.name ? (<><dt>Name</dt><dd>{r.name}</dd></>) : null}
          {r.email ? (<><dt>Email</dt><dd>{r.email}</dd></>) : null}
          {r.phone ? (<><dt>Phone</dt><dd>{r.phone}</dd></>) : null}
        </dl>
      ) : null}
    </div>
  );
}

function Evidence({ c }: { c: CaseRecord }) {
  const ev = c.evidence ?? [];
  if (!ev.length && !c.evidence_described) return <p className="rp-muted">No evidence was uploaded or described.</p>;
  return (
    <>
      {ev.length ? (
        <ul className="rp-ev">
          {ev.map((e) => {
            const url = e.type.startsWith("image/") ? evidenceUrl(c.ref, e.name) : undefined;
            return (
              <li key={e.name}>
                <span className="rp-ev-thumb">{url ? <img src={url} alt="" /> : <EvIcon type={e.type} />}</span>
                <span className="rp-ev-main">
                  <b>{e.name}</b>
                  <small>
                    {typeShort(e.type)} · {fmtBytes(e.size)}
                  </small>
                  {e.note ? <span className="rp-ev-note">{e.note}</span> : null}
                </span>
              </li>
            );
          })}
        </ul>
      ) : null}
      {c.evidence_described ? (
        <p className="rp-described">
          <b>Described, not uploaded:</b> {c.evidence_described}
        </p>
      ) : null}
    </>
  );
}

function IntakeRecord({ c }: { c: CaseRecord }) {
  const a = c.answers ?? {};
  const order = Object.keys(FIELDS);
  const keys = Object.keys(a)
    .filter((k) => !["name", "email", "phone", "reporter_name", "reporter_email", "reporter_phone", "pin"].includes(k))
    .sort((x, y) => (order.indexOf(x) === -1 ? 999 : order.indexOf(x)) - (order.indexOf(y) === -1 ? 999 : order.indexOf(y)));
  const rows = keys.map((k) => [k, answerText(k, a[k])] as const).filter(([, v]) => v);
  if (!rows.length) return null;
  return (
    <details className="rp-intake">
      <summary>Answers as captured at intake ({rows.length})</summary>
      <dl className="rp-kv">
        {rows.map(([k, v]) => (
          <div key={k} className="rp-kv-row">
            <dt>{fieldLabel(k)}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
    </details>
  );
}

function Activity({ c }: { c: CaseRecord }) {
  const list = c.activity ?? [];
  if (!list.length) return <p className="rp-muted">No activity yet.</p>;
  return (
    <ol className="rp-activity">
      {list.map((a, i) => (
        <li key={`${a.when}-${i}`}>
          <span className="rp-act-when">{showWhen(a.when)}</span>
          <span>
            <b>{a.who}</b> {a.what}
          </span>
        </li>
      ))}
    </ol>
  );
}

function Meta({ c }: { c: CaseRecord }) {
  return (
    <dl className="rp-kv rp-meta">
      <div className="rp-kv-row">
        <dt>Channel</dt>
        <dd>{c.intake.channel === "voice" ? "Voice call, Speak-Up helpline agent" : "Written on the web"}</dd>
      </div>
      <div className="rp-kv-row">
        <dt>Language</dt>
        <dd>{c.intake.language === "hi" ? "Hindi" : "English"}</dd>
      </div>
      <div className="rp-kv-row">
        <dt>Started</dt>
        <dd>{showWhen(c.intake.started)}</dd>
      </div>
      <div className="rp-kv-row">
        <dt>Duration</dt>
        <dd>{fmtDuration(c.intake.duration_s)}</dd>
      </div>
      {c.pin_hash ? (
        <div className="rp-kv-row">
          <dt>Follow-up PIN</dt>
          <dd>Set by the reporter; stored as a hash only</dd>
        </div>
      ) : null}
      {c.tags?.length ? (
        <div className="rp-kv-row">
          <dt>Tags</dt>
          <dd>{c.tags.map((t) => `#${t}`).join("  ")}</dd>
        </div>
      ) : null}
    </dl>
  );
}

function Header({ c }: { c: CaseRecord }) {
  const where = whereText(c);
  const u = unitByCode(c.unit_code);
  const whereSub = u ? `${unitKindLabel(u.kind)}, ${c.location?.city ?? u.city}` : c.location?.city ?? "";
  const kindLine = c.kind === "ethics" ? (c.track === "danger" ? "Ethics case · reported as urgent danger" : "Ethics case") : c.kind === "service" ? "Customer-care contact (redirected)" : "HR grievance (routed)";
  return (
    <header className="rp-head">
      <div className="rp-head-top">
        <span className="rp-ref">{c.ref}</span>
        {c.filed_here ? <FiledHere /> : null}
        <span className="rp-kind">{kindLine}</span>
        {c.kind === "ethics" ? (
          <span className="rp-conf">
            <Lock size={12} aria-hidden /> Strictly confidential
          </span>
        ) : null}
      </div>
      <h1>{c.title}</h1>
      <div className="rp-badges">
        <StatusPill s={c.status} />
        {c.priority ? <PriorityBadge p={c.priority} /> : null}
        {c.category ? <CategoryChip id={c.category} /> : null}
      </div>
      <dl className="rp-facts">
        <div>
          <dt>Received</dt>
          <dd>{fmtDateTime(c.received)}</dd>
        </div>
        <div>
          <dt>Assigned to</dt>
          <dd>{teamLabel(c.assigned_team)}</dd>
        </div>
        <div>
          <dt>Where</dt>
          <dd>
            {where.main}
            {whereSub ? <small>{whereSub}</small> : null}
          </dd>
        </div>
        <div>
          <dt>Reporter</dt>
          <dd>
            {c.reporter.anonymity === "anonymous" ? "Anonymous" : reporterLabel(c.reporter.relationship)}
            <small>{ANON_SHORT[c.reporter.anonymity] ?? anonymityLabel(c.reporter.anonymity)}</small>
          </dd>
        </div>
        {c.kind === "ethics" && c.priority ? (
          <div className="rp-facts-wide">
            <dt>Priority</dt>
            <dd>
              {priorityInfo(c.priority)?.label} <SlaLine c={c} />
            </dd>
          </div>
        ) : null}
      </dl>
    </header>
  );
}

function EthicsBody({ c }: { c: CaseRecord }) {
  const cat = categoryOf(c.category);
  const routing = c.routing?.length ? c.routing : cat?.routing ?? [c.assigned_team];
  const when = whenText(c);
  const people = c.people ?? [];
  let n = 0;
  return (
    <>
      <Section n={++n} title="Executive summary">
        <p className="rp-lede">{c.summary}</p>
      </Section>

      <Section n={++n} title="Allegations">
        {c.allegations?.length ? (
          <table className="rp-table">
            <thead>
              <tr>
                <th>Allegation</th>
                <th>Category</th>
                <th>Applicable policy</th>
              </tr>
            </thead>
            <tbody>
              {c.allegations.map((a, i) => (
                <tr key={i}>
                  <td>{a.text}</td>
                  <td>{categoryLabel(a.category)}</td>
                  <td>{a.policy}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p>
            {categoryLabel(c.category)}. Policy: {cat?.policy ?? "Code of Conduct"}.
          </p>
        )}
        {c.issue_types?.length ? <p className="rp-muted rp-issues">Issue types: {c.issue_types.map(issueLabel).join(", ")}</p> : null}
      </Section>

      <Section n={++n} title="Timeline of events">
        {when ? (
          <p className="rp-when">
            <b>When it happened:</b> {when}
          </p>
        ) : null}
        {c.timeline?.length ? (
          <ol className="rp-timeline">
            {c.timeline.map((t, i) => (
              <li key={i}>
                <span className="rp-tl-when">{showWhen(t.when)}</span>
                <span className="rp-tl-what">{t.what}</span>
              </li>
            ))}
          </ol>
        ) : (
          <p className="rp-muted">{when ? "No further timeline was given." : "No dates or timeline were given."}</p>
        )}
      </Section>

      <Section n={++n} title="People involved">
        {people.length ? (
          <table className="rp-table">
            <thead>
              <tr>
                <th>Involvement</th>
                <th>Role</th>
                <th>Name</th>
                <th>Unit</th>
                <th>Note</th>
              </tr>
            </thead>
            <tbody>
              {people.map((p, i) => (
                <tr key={i}>
                  <td>
                    <span className={`rp-person rp-person-${p.kind}`}>{personKindLabel(p.kind)}</span>
                  </td>
                  <td>{p.role}</td>
                  <td>{p.name ?? <span className="rp-muted">Not given</span>}</td>
                  <td>{p.unit_code ? <span className="rp-mono">{p.unit_code}</span> : <span className="rp-muted">–</span>}</td>
                  <td>{p.note ?? ""}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p className="rp-muted">The reporter named no one else.</p>
        )}
        <p className="rp-muted rp-small">People reported are recorded neutrally as subjects. Nothing in this report is a finding.</p>
      </Section>

      <Section n={++n} title="Location">
        <p>
          <b>{whereText(c).main}</b>
          <br />
          <span className="rp-muted">{whereText(c).sub}</span>
        </p>
      </Section>

      <Section n={++n} title="Evidence">
        <Evidence c={c} />
      </Section>

      <Section n={++n} title="Reporter">
        <Reporter c={c} />
      </Section>

      <Section n={++n} title="Triage rationale">
        {c.triage?.length ? (
          <ul className="rp-list">
            {c.triage.map((t, i) => (
              <li key={i}>{t}</li>
            ))}
          </ul>
        ) : (
          <p className="rp-muted">No triage notes.</p>
        )}
      </Section>

      <Section n={++n} title="Risk and priority">
        <div className="rp-risk">
          <PriorityBadge p={c.priority} />
          <SlaLine c={c} />
        </div>
        {c.priority_reasons?.length ? (
          <ul className="rp-list">
            {c.priority_reasons.map((r, i) => (
              <li key={i}>{r}</li>
            ))}
          </ul>
        ) : null}
      </Section>

      <Section n={++n} title="Recommended routing">
        <ol className="rp-routing">
          {routing.map((t) => (
            <li key={t}>
              <b>{teamLabel(t)}</b>
              {teamNote(t) ? <span>{teamNote(t)}</span> : null}
            </li>
          ))}
        </ol>
        {c.routing_note && !routing.some((t) => teamNote(t) === c.routing_note) ? <p className="rp-note">{c.routing_note}</p> : null}
      </Section>

      <Section n={++n} title="Suggested next steps">
        {c.next_steps?.length ? (
          <ul className="rp-checks">
            {c.next_steps.map((s, i) => (
              <li key={i}>{s}</li>
            ))}
          </ul>
        ) : (
          <p className="rp-muted">None suggested.</p>
        )}
      </Section>

      <Section n={++n} title="Questions for the investigation">
        {c.questions?.length ? (
          <ol className="rp-qs">
            {c.questions.map((q, i) => (
              <li key={i}>{q}</li>
            ))}
          </ol>
        ) : (
          <p className="rp-muted">None suggested.</p>
        )}
      </Section>

      {c.statements?.length ? (
        <Section n={++n} title="Key statements (verbatim)">
          {c.statements.map((s, i) => (
            <blockquote key={i} className="rp-quote">
              {s.replace(/^"|"$/g, "")}
            </blockquote>
          ))}
        </Section>
      ) : null}

      <Section n={++n} title="Intake">
        <Meta c={c} />
        <IntakeRecord c={c} />
      </Section>

      <Section n={++n} title="Activity">
        <Activity c={c} />
      </Section>
    </>
  );
}

function ShortBody({ c }: { c: CaseRecord }) {
  const service = c.kind === "service";
  return (
    <>
      <div className="rp-routed">
        <b>{service ? "Routed to customer care" : "Routed to HR Operations"}</b>
        <span>
          {service
            ? "Closed at intake as a customer-service request. No ethics concern was raised, so there is no investigation."
            : "A personal HR matter with no misconduct alleged. HR Operations handles it under the usual HR process; there is no ethics investigation."}
        </span>
      </div>
      <Section title={service ? "What the customer wanted" : "What the employee asked for"}>
        <p className="rp-lede">{c.summary}</p>
        <dl className="rp-kv">
          {service && c.service ? (
            <>
              <div className="rp-kv-row">
                <dt>Need</dt>
                <dd>{c.service.need}</dd>
              </div>
              <div className="rp-kv-row">
                <dt>Order reference</dt>
                <dd>{c.service.order_ref ? <span className="rp-mono">{c.service.order_ref}</span> : <span className="rp-muted">Not given</span>}</dd>
              </div>
              {c.service.store_code ? (
                <div className="rp-kv-row">
                  <dt>Store</dt>
                  <dd>{whereText({ ...c, unit_code: c.service.store_code }).main}</dd>
                </div>
              ) : null}
            </>
          ) : null}
          {!service && c.hr ? (
            <>
              <div className="rp-kv-row">
                <dt>Topic</dt>
                <dd>{c.hr.topic}</dd>
              </div>
              {c.hr.unit_code ? (
                <div className="rp-kv-row">
                  <dt>Unit</dt>
                  <dd>{whereText({ ...c, unit_code: c.hr.unit_code }).main}</dd>
                </div>
              ) : null}
            </>
          ) : null}
          {c.reporter.anonymity !== "anonymous" && (c.reporter.name || c.reporter.phone || c.reporter.email) ? (
            <div className="rp-kv-row">
              <dt>Contact</dt>
              <dd>{[c.reporter.name, c.reporter.phone, c.reporter.email].filter(Boolean).join(" · ")}</dd>
            </div>
          ) : null}
        </dl>
      </Section>
      <Section title="Intake">
        <Meta c={c} />
        <IntakeRecord c={c} />
      </Section>
      <Section title="Activity">
        <Activity c={c} />
      </Section>
    </>
  );
}

const TOC = [
  "Executive summary",
  "Allegations",
  "Timeline of events",
  "People involved",
  "Location",
  "Evidence",
  "Reporter",
  "Triage rationale",
  "Risk and priority",
  "Recommended routing",
  "Suggested next steps",
  "Questions for the investigation",
  "Key statements (verbatim)",
  "Intake",
  "Activity",
];

function Aside({ c }: { c: CaseRecord }) {
  return (
    <aside className="rp-aside rp-noprint" aria-label="Case actions">
      <div className="rp-aside-box">
        <label className="rp-status">
          <span>Status</span>
          <select value={c.status} onChange={(e) => updateStatus(c.ref, e.target.value as Status)}>
            {STATUSES.map((s) => (
              <option key={s} value={s}>
                {STATUS_LABEL[s]}
              </option>
            ))}
          </select>
        </label>
        <p className="rp-aside-note">Changes are logged in Activity as {OFFICER.name} and kept in this browser.</p>
        <button type="button" className="cx-btn rp-print" onClick={() => window.print()}>
          <Printer size={14} aria-hidden /> Print / Save as PDF
        </button>
      </div>
      {c.kind === "ethics" ? (
        <nav className="rp-aside-box rp-toc" aria-label="Sections">
          <b>In this report</b>
          <ol>
            {TOC.filter((t) => t !== "Key statements (verbatim)" || c.statements?.length).map((t) => (
              <li key={t}>
                <a href={`#s-${slug(t)}`} onClick={(e) => {
                  e.preventDefault();
                  document.getElementById(`s-${slug(t)}`)?.scrollIntoView({ behavior: "smooth", block: "start" });
                }}>
                  {t}
                </a>
              </li>
            ))}
          </ol>
        </nav>
      ) : null}
    </aside>
  );
}

export function CaseReport() {
  const { ref: pathRef } = useParams();
  const [params] = useSearchParams();
  useCases(); // re-render on store changes
  const ref = params.get("ref") ?? "";
  const c = ref ? caseByRef(ref) : undefined;

  useEffect(() => {
    document.title = c ? `${c.ref} · Case report · Sutrava Ethics Office` : "Case report · Sutrava Ethics Office";
  }, [c]);

  // A closed <details> prints closed: open the intake record for print.
  useEffect(() => {
    const open = () => document.querySelectorAll<HTMLDetailsElement>(".rp-intake").forEach((d) => (d.open = true));
    window.addEventListener("beforeprint", open);
    return () => window.removeEventListener("beforeprint", open);
  }, []);

  if (pathRef && pathRef !== "case") return <Navigate to={`/cases/case?ref=${encodeURIComponent(pathRef)}`} replace />;

  return (
    <div className="rp">
      <div className="rp-bar rp-noprint">
        <Link to={c ? `/cases${c.kind === "ethics" ? "" : `?seg=${c.kind}`}` : "/cases"} className="rp-back">
          <ArrowLeft size={15} aria-hidden /> Back to cases
        </Link>
        <span className="rp-bar-title">Ethics Office · Case report</span>
      </div>
      {c ? (
        <div className={`rp-layout${c.kind === "ethics" ? "" : " rp-layout-short"}`}>
          <article className="rp-doc">
            <p className="rp-print-head">Sutrava Apparel Ltd · Ethics Office · Strictly confidential</p>
            <Header c={c} />
            {c.kind === "ethics" ? <EthicsBody c={c} /> : <ShortBody c={c} />}
            <p className="rp-print-foot">
              Printed {fmtDate(new Date().toISOString())} by {OFFICER.name}, {OFFICER.role}. This report records what the reporter said; it is not a finding.
            </p>
          </article>
          <Aside c={c} />
        </div>
      ) : (
        <div className="rp-missing">
          <h1>No case with reference {ref ? <span className="rp-mono">{ref}</span> : "given"}</h1>
          <p>Check the reference, or find the case in the console. Reports filed in another browser are not visible here.</p>
          <Link to="/cases" className="cx-btn">
            Open the case list
          </Link>
        </div>
      )}
    </div>
  );
}
