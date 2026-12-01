/**
 * `/`: Sutrava's Contact Us page (there is no homepage). Customer care, a store
 * locator teaser, the corporate directory, and the Ethics & Speak-Up Helpline:
 * what it is for, the confidentiality and non-retaliation promise, and the
 * "Speak up" button that starts the call and opens `/speak-up`. The shell draws
 * the brand header and footer.
 */
import { ArrowUpRight, Clock, Mail, MapPin, Phone, Search, ShieldCheck, Store } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { COMPANY, UNITS, searchUnits, type Unit } from "../data/company";
import { startHelplineCall } from "../voice/call";
import "../styles/contact.css";

const C = COMPANY.contact;
const H = COMPANY.helpline;
const tel = (n: string) => `tel:${n.replace(/[^0-9+]/g, "")}`;

const RAISE = [
  "Fraud, theft or false expense claims",
  "Bribes, kickbacks or improper gifts",
  "Sexual harassment (POSH)",
  "Harassment, bullying or discrimination",
  "Unsafe work, fire risk or an injury",
  "Child labour, forced labour or unpaid wages",
  "Misuse of customer or employee data",
  "Conflicts of interest and vendor favouritism",
  "Tampered or counterfeit products",
  "Retaliation for speaking up",
];

/** A spread of stores to show before anything is typed: one per city, first few cities. */
function featuredStores(): Unit[] {
  const seen = new Set<string>();
  const out: Unit[] = [];
  for (const code of ["ST-BLR-07", "ST-MUM-03", "ST-DEL-04", "ST-CHE-05", "ST-HYD-02", "ST-KOL-02"]) {
    const u = UNITS.find((x) => x.code === code);
    if (u && !seen.has(u.city)) {
      seen.add(u.city);
      out.push(u);
    }
  }
  return out;
}

function StoreFinder() {
  const [q, setQ] = useState("");
  const featured = useMemo(featuredStores, []);
  const list = q.trim() ? searchUnits(q, ["store", "franchise"], 6) : featured;
  return (
    <section className="ct-stores" aria-labelledby="ct-stores-h">
      <div className="ct-stores-head">
        <h2 id="ct-stores-h">Visit a store</h2>
        <p>{C.stores.count_line}. Try on, exchange, or collect an online order.</p>
      </div>
      <label className="ct-search">
        <Search size={16} aria-hidden />
        <span className="sr-only">Search stores by city, area or PIN code</span>
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="City, area or PIN code" autoComplete="off" />
      </label>
      {list.length ? (
        <ul className="ct-store-list">
          {list.map((u) => (
            <li key={u.code}>
              <div>
                <b>{u.name}</b>
                <span>
                  {u.address ? `${u.address}, ` : ""}
                  {u.city} {u.pin}
                </span>
              </div>
              {u.kind === "franchise" ? <em>Franchise</em> : null}
            </li>
          ))}
        </ul>
      ) : (
        <p className="ct-empty">
          No Sutrava store matches “{q.trim()}”. Try a nearby city, or shop online with free returns at any store.
        </p>
      )}
      <p className="ct-small">
        <Store size={14} aria-hidden /> {C.stores.locator}
      </p>
    </section>
  );
}

function Helpline() {
  // Starts the call (when voice is on) and opens /speak-up (voice/call.ts).
  const speakUp = () => startHelplineCall();
  return (
    <section className="ct-ethics" id="ethics" aria-labelledby="ct-ethics-h">
      <div className="ct-ethics-inner">
        <div className="ct-ethics-lead">
          <span className="ct-ethics-mark" aria-hidden>
            <ShieldCheck size={22} strokeWidth={1.6} />
          </span>
          <h2 id="ct-ethics-h">{H.name}</h2>
          <p className="ct-ethics-intro">
            If something at Sutrava is not right, tell us. Employees, contract and agency workers, store and franchise
            staff, vendors, customers and anyone else can raise a concern about our business, in confidence.
          </p>
          <p className="ct-ethics-hours">
            Open {H.hours === "24x7" ? "24 hours a day, 7 days a week" : H.hours}, in {H.languages.join(" and ")}.
          </p>
          <div className="ct-ethics-actions">
            <button type="button" className="ct-speak" data-stage-thing="nav:speak-up" onClick={speakUp}>
              Speak up now
            </button>
          </div>
          <p className="ct-ethics-note">
            The helpline listens, asks a few careful questions and files your report with the Ethics Office. You get a case
            reference and a PIN to follow up, even if you stay anonymous.
          </p>
        </div>

        <div className="ct-ethics-side">
          <h3>What you can raise</h3>
          <ul className="ct-raise">
            {RAISE.map((r) => (
              <li key={r}>{r}</li>
            ))}
          </ul>
          <div className="ct-orders">
            <h3>An order, a delivery or a return?</h3>
            <p>
              Customer care can sort that out fastest, on {C.customer_care.phone}. If you raise it on the helpline anyway, that is
              fine: we will pass it to the right team.
            </p>
          </div>
        </div>

        <dl className="ct-promises">
          <div>
            <dt>Confidential</dt>
            <dd>Only the Ethics Office sees who you are, and never the people you report.</dd>
          </div>
          <div>
            <dt>Anonymous if you prefer</dt>
            <dd>{H.anonymity}</dd>
          </div>
          <div>
            <dt>No retaliation</dt>
            <dd>{H.non_retaliation}</dd>
          </div>
        </dl>

        <div className="ct-ethics-foot">
          <p>
            <Mail size={14} aria-hidden /> <a href={`mailto:${H.email}`}>{H.email}</a>
          </p>
          <p>
            <MapPin size={14} aria-hidden /> {H.postal.attention}, {H.postal.lines.join(", ")}, {H.postal.city}{" "}
            {H.postal.pin}
          </p>
          <p className="ct-ethics-ac">{H.audit_committee}</p>
          <p className="ct-ethics-policy">
            Governed by our {H.policy}. {H.ethics_office}
          </p>
        </div>
      </div>
    </section>
  );
}

function DirRow({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="ct-dir-row">
      <h3>{title}</h3>
      <div className="ct-dir-body">{children}</div>
    </div>
  );
}

export function Contact() {
  const cc = C.customer_care;
  // A link to a section (#ethics, or the old #speak-up) lands on it once the page has drawn. The section
  // only explains the line: the call itself is on its own route, /speak-up/.
  useEffect(() => {
    const hash = window.location.hash;
    if (hash !== "#ethics" && hash !== "#speak-up") return;
    if (hash === "#speak-up") window.history.replaceState(window.history.state, "", `${window.location.pathname}${window.location.search}#ethics`);
    requestAnimationFrame(() => document.getElementById("ethics")?.scrollIntoView());
  }, []);
  return (
    <div className="ct">
      <header className="ct-hero">
        <h1>Contact Sutrava</h1>
        <p>
          For orders, returns and stores, start with customer care. To raise a concern about how we do business, use the
          Ethics & Speak-Up Helpline, open day and night.
        </p>
        <nav className="ct-jump" aria-label="On this page">
          <a href="#care">Customer care</a>
          <a href="#stores">Stores</a>
          <a href="#ethics">Ethics & Speak-Up</a>
          <a href="#directory">Corporate office, press, careers</a>
          <a href="#grievance">Grievance Officer</a>
        </nav>
      </header>

      <div className="ct-top">
        <section className="ct-care" id="care" aria-labelledby="ct-care-h">
          <h2 id="ct-care-h">Customer care</h2>
          <a className="ct-care-phone" href={tel(cc.phone)}>
            <Phone size={20} strokeWidth={1.6} aria-hidden /> {cc.phone}
          </a>
          <ul className="ct-care-meta">
            <li>
              <Clock size={14} aria-hidden /> {cc.hours}
            </li>
            <li>
              <Mail size={14} aria-hidden /> <a href={`mailto:${cc.email}`}>{cc.email}</a>
            </li>
            <li>In {cc.languages.join(", ")}</li>
          </ul>
          <div className="ct-care-grid">
            <div>
              <h3>Orders and delivery</h3>
              <p>{cc.order_help}</p>
            </div>
            <div>
              <h3>Returns and exchanges</h3>
              <p>{cc.returns}</p>
            </div>
          </div>
          <p className="ct-care-tip">
            <b>Have your order number ready.</b> It is in your confirmation email and SMS, and under My Orders. For a store
            purchase, the bill number works too.
          </p>
        </section>
        <div id="stores">
          <StoreFinder />
        </div>
      </div>

      <Helpline />

      <section className="ct-dir" id="directory" aria-labelledby="ct-dir-h">
        <h2 id="ct-dir-h">Everyone else</h2>
        <div className="ct-dir-grid">
          <DirRow title="Corporate office">
            <p>{C.corporate.name}</p>
            <address>
              {C.corporate.address.map((l) => (
                <span key={l}>{l}</span>
              ))}
            </address>
            <p>
              <a href={tel(C.corporate.phone)}>{C.corporate.phone}</a> · <a href={`mailto:${C.corporate.email}`}>{C.corporate.email}</a>
            </p>
            <p className="ct-muted">{C.corporate.hours}</p>
          </DirRow>
          <DirRow title="Press and media">
            <p>
              <a href={`mailto:${C.press.email}`}>{C.press.email}</a>
            </p>
            <p className="ct-muted">{C.press.note}</p>
          </DirRow>
          <DirRow title="Careers">
            <p>
              <a href={`mailto:${C.careers.email}`}>{C.careers.email}</a>
            </p>
            <p className="ct-muted">{C.careers.note}</p>
          </DirRow>
          <div id="grievance">
            <DirRow title={`${C.grievance_officer.title} (personal data)`}>
              <p>
                {C.grievance_officer.name}, under the {C.grievance_officer.law}
              </p>
              <p>
                <a href={`mailto:${C.grievance_officer.email}`}>{C.grievance_officer.email}</a>
              </p>
              <address>
                {C.grievance_officer.address.map((l) => (
                  <span key={l}>{l}</span>
                ))}
              </address>
              <p className="ct-muted">{C.grievance_officer.response}</p>
            </DirRow>
          </div>
          <DirRow title={C.company_secretary.title}>
            <p>{C.company_secretary.name}</p>
            <p>
              <a href={`mailto:${C.company_secretary.email}`}>{C.company_secretary.email}</a>
            </p>
            <p>
              Investors: <a href={`mailto:${C.company_secretary.investors_email}`}>{C.company_secretary.investors_email}</a>
            </p>
            <address>
              {C.company_secretary.address.map((l) => (
                <span key={l}>{l}</span>
              ))}
            </address>
          </DirRow>
          <DirRow title="Shop online">
            <p>
              <a href={`https://${COMPANY.company.website}`} onClick={(e) => e.preventDefault()}>
                {COMPANY.company.website} <ArrowUpRight size={13} aria-hidden />
              </a>
            </p>
            <p className="ct-muted">{COMPANY.company.app}</p>
          </DirRow>
        </div>
      </section>
    </div>
  );
}
