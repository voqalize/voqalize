/**
 * `/cases`: the Ethics Office's case-management console (no agent here). KPIs
 * for the last 30 days, two charts, segments (ethics / customer care / HR /
 * all), a filter rail, saved views, sort and a dense table that opens each case
 * report. Records filed in this browser sit on top of the seeds with a
 * "Filed here" tag. At phone width the table becomes cards and the filter rail
 * a drawer.
 */
import { ArrowDown, ArrowUp, Download, EyeOff, Filter, Paperclip, Search, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { unitByCode } from "../data/company";
import type { CaseRecord, Priority, Status } from "../data/types";
import { CategoryChip, FiledHere, KindChip, PriorityBadge, StatusPill } from "../cases/Badges";
import { CategoryBars, WeeklyColumns } from "../cases/Charts";
import {
  type CaseFilters,
  type CityOf,
  EMPTY_FILTERS,
  type Segment,
  type SortKey,
  UNIT_KIND_LABEL,
  type UnitKind,
  activeFilterCount,
  allTags,
  applyFilters,
  byCategory,
  byWeek,
  computeKpis,
  evidenceCount,
  istDay,
  segmentCounts,
  unitKindOf,
} from "../cases/filters";
import {
  ANONYMITY,
  CATEGORIES,
  PRIORITIES,
  REPORTER_TYPES,
  STATUSES,
  STATUS_LABEL,
  anonymityLabel,
  categoryShort,
  fmtDate,
  fmtDuration,
  reporterLabel,
  reporterShown,
  teamLabel,
} from "../cases/labels";
import { OFFICER, useCases } from "../cases/store";
import "../styles/cases.css";

const cityOf: CityOf = (c) => c.location?.city ?? unitByCode(c.unit_code)?.city;

const SEGMENTS: { id: Segment; label: string }[] = [
  { id: "ethics", label: "Ethics cases" },
  { id: "service", label: "Customer care (redirected)" },
  { id: "hr", label: "HR grievances" },
  { id: "all", label: "All contacts" },
];

const DAY = 86_400_000;
const daysAgo = (n: number) => istDay(new Date(Date.now() - n * DAY).toISOString());

interface View {
  id: string;
  label: string;
  apply: (f: CaseFilters) => CaseFilters;
}
const VIEWS: View[] = [
  { id: "open", label: "Open ethics cases", apply: () => ({ ...EMPTY_FILTERS, statuses: ["new", "triaged", "investigating"] }) },
  {
    id: "urgent",
    label: "Critical and high, open",
    apply: () => ({ ...EMPTY_FILTERS, priorities: ["critical", "high"], statuses: ["new", "triaged", "investigating"], sort: "priority" }),
  },
  { id: "new", label: "New, awaiting triage", apply: () => ({ ...EMPTY_FILTERS, statuses: ["new"] }) },
  { id: "posh", label: "POSH matters (Internal Committee)", apply: () => ({ ...EMPTY_FILTERS, categories: ["posh"] }) },
  { id: "anon", label: "Anonymous reporters", apply: () => ({ ...EMPTY_FILTERS, segment: "all", anonymity: ["anonymous"] }) },
  { id: "evidence", label: "Cases with evidence", apply: () => ({ ...EMPTY_FILTERS, evidence: "yes" }) },
  { id: "week", label: "All contacts, last 7 days", apply: () => ({ ...EMPTY_FILTERS, segment: "all", from: daysAgo(6) }) },
];

function toggle<T>(xs: T[], x: T): T[] {
  return xs.includes(x) ? xs.filter((y) => y !== x) : [...xs, x];
}

function unitCell(c: CaseRecord) {
  const u = unitByCode(c.unit_code);
  const city = cityOf(c);
  if (!u) return { main: c.unit_code ?? city ?? "Not given", sub: c.unit_code && city ? city : "", code: "" };
  return { main: u.name, sub: city ?? u.city, code: u.code };
}

function csvOf(list: CaseRecord[]): string {
  const esc = (s: unknown) => `"${String(s ?? "").replace(/"/g, '""')}"`;
  const head = ["Reference", "Kind", "Title", "Category", "Priority", "Status", "Unit", "City", "Reporter", "Evidence", "Received", "Assigned"];
  const rows = list.map((c) => [
    c.ref,
    c.kind,
    c.title,
    categoryShort(c.category),
    c.priority ?? "",
    STATUS_LABEL[c.status],
    c.unit_code ?? "",
    cityOf(c) ?? "",
    reporterShown(c),
    evidenceCount(c),
    fmtDate(c.received),
    teamLabel(c.assigned_team),
  ]);
  return [head, ...rows].map((r) => r.map(esc).join(",")).join("\n");
}

function download(name: string, text: string) {
  try {
    const url = URL.createObjectURL(new Blob([text], { type: "text/csv;charset=utf-8" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch {
    /* downloads blocked: nothing to do */
  }
}

/* ---------- KPIs ---------- */

function Kpis({ list }: { list: CaseRecord[] }) {
  const k = useMemo(() => computeKpis(list), [list]);
  const delta = k.contacts - k.contactsPrev;
  return (
    <section className="cx-kpis" aria-label="Last 30 days">
      <div className="cx-kpi">
        <span className="cx-kpi-label">Contacts, last 30 days</span>
        <b>{k.contacts}</b>
        <span className="cx-kpi-sub">
          {delta === 0 ? "Same as" : delta > 0 ? `${delta} more than` : `${-delta} fewer than`} the 30 days before
        </span>
      </div>
      <div className="cx-kpi cx-kpi-key">
        <span className="cx-kpi-label">Genuine ethics cases</span>
        <b>{k.ethics}</b>
        <span className="cx-kpi-sub">{k.ethicsShare}% of contacts · {k.openEthics} open overall</span>
      </div>
      <div className="cx-kpi">
        <span className="cx-kpi-label">Redirected to customer care</span>
        <b>{k.service}</b>
        <span className="cx-kpi-sub">{k.serviceShare}% of contacts, closed at intake</span>
      </div>
      <div className="cx-kpi">
        <span className="cx-kpi-label">HR grievances routed</span>
        <b>{k.hr}</b>
        <span className="cx-kpi-sub">{k.hrShare}% of contacts, sent to HR Operations</span>
      </div>
      <div className={`cx-kpi${k.criticalOpen ? " cx-kpi-alert" : ""}`}>
        <span className="cx-kpi-label">Critical, open</span>
        <b>{k.criticalOpen}</b>
        <span className="cx-kpi-sub">{k.highOpen} high priority open</span>
      </div>
      <div className="cx-kpi">
        <span className="cx-kpi-label">Median intake time</span>
        <b>{fmtDuration(k.medianIntakeS)}</b>
        <span className="cx-kpi-sub">Ethics cases {fmtDuration(k.medianEthicsIntakeS)}</span>
      </div>
    </section>
  );
}

/* ---------- Filter rail ---------- */

function Group({ title, children, count }: { title: string; children: React.ReactNode; count?: number }) {
  return (
    <details className="cx-group" open>
      <summary>
        {title}
        {count ? <span className="cx-group-n">{count}</span> : null}
      </summary>
      <div className="cx-group-body">{children}</div>
    </details>
  );
}

function Check({ on, label, n, onChange }: { on: boolean; label: React.ReactNode; n?: number; onChange: () => void }) {
  return (
    <label className={`cx-check${on ? " is-on" : ""}`}>
      <input type="checkbox" checked={on} onChange={onChange} />
      <span className="cx-check-label">{label}</span>
      {n !== undefined ? <span className="cx-check-n">{n}</span> : null}
    </label>
  );
}

function FilterRail({
  f,
  set,
  pool,
  tags,
  cities,
}: {
  f: CaseFilters;
  set: (p: Partial<CaseFilters>) => void;
  pool: CaseRecord[];
  tags: string[];
  cities: string[];
}) {
  const count = (pred: (c: CaseRecord) => boolean) => pool.filter(pred).length;
  const ethicsOnly = f.segment === "ethics" || f.segment === "all";
  const unitKinds = (Object.keys(UNIT_KIND_LABEL) as UnitKind[]).filter((k) => pool.some((c) => unitKindOf(c.unit_code) === k));
  const reporters = REPORTER_TYPES.filter((r) => pool.some((c) => c.reporter.relationship === r.id));
  const [showAllCities, setShowAllCities] = useState(false);
  const cityList = showAllCities ? cities : cities.slice(0, 8);
  return (
    <div className="cx-rail-inner">
      {ethicsOnly ? (
        <>
          <Group title="Priority" count={f.priorities.length}>
            {PRIORITIES.map((p) => (
              <Check
                key={p.id}
                on={f.priorities.includes(p.id)}
                label={<PriorityBadge p={p.id} />}
                n={count((c) => c.priority === p.id)}
                onChange={() => set({ priorities: toggle(f.priorities, p.id as Priority) })}
              />
            ))}
          </Group>
          <Group title="Category" count={f.categories.length}>
            {CATEGORIES.map((c) => (
              <Check
                key={c.id}
                on={f.categories.includes(c.id)}
                label={c.short}
                n={count((x) => x.category === c.id)}
                onChange={() => set({ categories: toggle(f.categories, c.id) })}
              />
            ))}
          </Group>
        </>
      ) : null}
      <Group title="Status" count={f.statuses.length}>
        {STATUSES.map((s) => (
          <Check
            key={s}
            on={f.statuses.includes(s)}
            label={STATUS_LABEL[s]}
            n={count((c) => c.status === s)}
            onChange={() => set({ statuses: toggle(f.statuses, s as Status) })}
          />
        ))}
      </Group>
      <Group title="Received" count={(f.from ? 1 : 0) + (f.to ? 1 : 0)}>
        <div className="cx-presets">
          {[
            ["7 days", 6],
            ["30 days", 29],
            ["90 days", 89],
          ].map(([l, n]) => (
            <button
              key={l}
              type="button"
              className={f.from === daysAgo(n as number) && !f.to ? "is-on" : ""}
              onClick={() => set({ from: daysAgo(n as number), to: undefined })}
            >
              {l}
            </button>
          ))}
        </div>
        <div className="cx-dates">
          <label>
            From
            <input type="date" value={f.from ?? ""} max={f.to} onChange={(e) => set({ from: e.target.value || undefined })} />
          </label>
          <label>
            To
            <input type="date" value={f.to ?? ""} min={f.from} onChange={(e) => set({ to: e.target.value || undefined })} />
          </label>
        </div>
      </Group>
      <Group title="Business unit" count={f.unitKinds.length}>
        {unitKinds.map((k) => (
          <Check
            key={k}
            on={f.unitKinds.includes(k)}
            label={UNIT_KIND_LABEL[k]}
            n={count((c) => unitKindOf(c.unit_code) === k)}
            onChange={() => set({ unitKinds: toggle(f.unitKinds, k) })}
          />
        ))}
      </Group>
      <Group title="Location" count={f.cities.length}>
        {cityList.map((city) => (
          <Check
            key={city}
            on={f.cities.includes(city)}
            label={city}
            n={count((c) => cityOf(c) === city)}
            onChange={() => set({ cities: toggle(f.cities, city) })}
          />
        ))}
        {cities.length > 8 ? (
          <button type="button" className="cx-more" onClick={() => setShowAllCities((v) => !v)}>
            {showAllCities ? "Show fewer" : `Show all ${cities.length} cities`}
          </button>
        ) : null}
      </Group>
      <Group title="Reporter" count={f.reporters.length + f.anonymity.length}>
        {ANONYMITY.map((a) => (
          <Check
            key={a.id}
            on={f.anonymity.includes(a.id as CaseRecord["reporter"]["anonymity"])}
            label={a.label}
            n={count((c) => c.reporter.anonymity === a.id)}
            onChange={() => set({ anonymity: toggle(f.anonymity, a.id as CaseRecord["reporter"]["anonymity"]) })}
          />
        ))}
        <div className="cx-sep" />
        {reporters.map((r) => (
          <Check
            key={r.id}
            on={f.reporters.includes(r.id)}
            label={r.label}
            n={count((c) => c.reporter.relationship === r.id)}
            onChange={() => set({ reporters: toggle(f.reporters, r.id) })}
          />
        ))}
      </Group>
      <Group title="Evidence" count={f.evidence !== "any" ? 1 : 0}>
        <div className="cx-seg3" role="radiogroup" aria-label="Evidence">
          {(
            [
              ["any", "Any"],
              ["yes", "Has evidence"],
              ["no", "None"],
            ] as const
          ).map(([v, l]) => (
            <button key={v} type="button" role="radio" aria-checked={f.evidence === v} className={f.evidence === v ? "is-on" : ""} onClick={() => set({ evidence: v })}>
              {l}
            </button>
          ))}
        </div>
      </Group>
      {tags.length ? (
        <Group title="Tags" count={f.tags.length}>
          <div className="cx-tags">
            {tags.map((t) => (
              <button key={t} type="button" className={f.tags.includes(t) ? "is-on" : ""} aria-pressed={f.tags.includes(t)} onClick={() => set({ tags: toggle(f.tags, t) })}>
                {t}
              </button>
            ))}
          </div>
        </Group>
      ) : null}
    </div>
  );
}

/* ---------- Active filter chips ---------- */

function ActiveChips({ f, set, clear }: { f: CaseFilters; set: (p: Partial<CaseFilters>) => void; clear: () => void }) {
  const chips: { key: string; label: string; drop: () => void }[] = [];
  for (const p of f.priorities) chips.push({ key: `p${p}`, label: `Priority: ${p[0].toUpperCase()}${p.slice(1)}`, drop: () => set({ priorities: f.priorities.filter((x) => x !== p) }) });
  for (const c of f.categories) chips.push({ key: `c${c}`, label: categoryShort(c), drop: () => set({ categories: f.categories.filter((x) => x !== c) }) });
  for (const s of f.statuses) chips.push({ key: `s${s}`, label: STATUS_LABEL[s], drop: () => set({ statuses: f.statuses.filter((x) => x !== s) }) });
  for (const k of f.unitKinds) chips.push({ key: `u${k}`, label: UNIT_KIND_LABEL[k], drop: () => set({ unitKinds: f.unitKinds.filter((x) => x !== k) }) });
  for (const c of f.cities) chips.push({ key: `y${c}`, label: c, drop: () => set({ cities: f.cities.filter((x) => x !== c) }) });
  for (const a of f.anonymity) chips.push({ key: `a${a}`, label: anonymityLabel(a), drop: () => set({ anonymity: f.anonymity.filter((x) => x !== a) }) });
  for (const r of f.reporters) chips.push({ key: `r${r}`, label: reporterLabel(r), drop: () => set({ reporters: f.reporters.filter((x) => x !== r) }) });
  if (f.evidence !== "any") chips.push({ key: "ev", label: f.evidence === "yes" ? "Has evidence" : "No evidence", drop: () => set({ evidence: "any" }) });
  if (f.from) chips.push({ key: "from", label: `From ${fmtDate(`${f.from}T12:00:00+05:30`)}`, drop: () => set({ from: undefined }) });
  if (f.to) chips.push({ key: "to", label: `To ${fmtDate(`${f.to}T12:00:00+05:30`)}`, drop: () => set({ to: undefined }) });
  for (const t of f.tags) chips.push({ key: `t${t}`, label: `#${t}`, drop: () => set({ tags: f.tags.filter((x) => x !== t) }) });
  if (!chips.length) return null;
  return (
    <div className="cx-chips">
      {chips.map((c) => (
        <button key={c.key} type="button" className="cx-chip" onClick={c.drop} aria-label={`Remove filter ${c.label}`}>
          {c.label}
          <X size={12} aria-hidden />
        </button>
      ))}
      <button type="button" className="cx-clear" onClick={clear}>
        Clear all
      </button>
    </div>
  );
}

/* ---------- Table and cards ---------- */

function SortHead({ k, label, f, set, className }: { k: SortKey; label: string; f: CaseFilters; set: (p: Partial<CaseFilters>) => void; className?: string }) {
  const on = f.sort === k;
  return (
    <th className={className} aria-sort={on ? (f.dir === "asc" ? "ascending" : "descending") : "none"}>
      <button type="button" className={`cx-sort${on ? " is-on" : ""}`} onClick={() => set(on ? { dir: f.dir === "asc" ? "desc" : "asc" } : { sort: k, dir: "desc" })}>
        {label}
        {on ? f.dir === "asc" ? <ArrowUp size={12} aria-hidden /> : <ArrowDown size={12} aria-hidden /> : null}
      </button>
    </th>
  );
}

const reportPath = (ref: string) => `/cases/case?ref=${encodeURIComponent(ref)}`;

function Reporter({ c }: { c: CaseRecord }) {
  if (c.reporter.anonymity === "anonymous")
    return (
      <span className="cx-anon">
        <EyeOff size={12} aria-hidden /> Anonymous
      </span>
    );
  return (
    <span>
      {reporterLabel(c.reporter.relationship)}
      {c.reporter.anonymity === "confidential" ? <small className="cx-sub">Confidential</small> : null}
    </span>
  );
}

function Evidence({ c }: { c: CaseRecord }) {
  const n = evidenceCount(c);
  if (n)
    return (
      <span className="cx-ev">
        <Paperclip size={12} aria-hidden /> {n}
      </span>
    );
  if (c.evidence_described) return <span className="cx-ev cx-ev-desc" title={c.evidence_described}>Described</span>;
  return <span className="cx-none">–</span>;
}

function What({ c }: { c: CaseRecord }) {
  if (c.kind === "ethics") return <CategoryChip id={c.category} />;
  return <KindChip kind={c.kind} />;
}

function Table({ list, f, set }: { list: CaseRecord[]; f: CaseFilters; set: (p: Partial<CaseFilters>) => void }) {
  const navigate = useNavigate();
  return (
    <div className="cx-table-wrap">
      <table className="cx-table">
        <thead>
          <tr>
            <th className="cx-c-ref">Reference</th>
            <th className="cx-c-title">Title</th>
            <th>Category</th>
            <SortHead k="priority" label="Priority" f={f} set={set} />
            <th>Unit / location</th>
            <th>Reporter</th>
            <th className="cx-c-num" title="Evidence files">
              <Paperclip size={12} aria-label="Evidence" />
            </th>
            <SortHead k="received" label="Received" f={f} set={set} />
            <SortHead k="status" label="Status" f={f} set={set} />
            <th>Assigned to</th>
          </tr>
        </thead>
        <tbody>
          {list.map((c) => {
            const u = unitCell(c);
            return (
              <tr key={c.ref} className={c.filed_here ? "is-filed" : ""} onClick={() => navigate(reportPath(c.ref))}>
                <td className="cx-c-ref">
                  <Link to={reportPath(c.ref)} onClick={(e) => e.stopPropagation()}>
                    {c.ref}
                  </Link>
                  {c.filed_here ? <FiledHere /> : null}
                </td>
                <td className="cx-c-title">
                  <span className="cx-title">{c.title}</span>
                </td>
                <td>
                  <What c={c} />
                </td>
                <td>
                  <PriorityBadge p={c.priority} />
                </td>
                <td>
                  <span className="cx-unit">{u.main}</span>
                  <small className="cx-sub">
                    {u.code ? <span className="cx-code">{u.code}</span> : null}
                    {u.code && u.sub ? " " : null}
                    {u.sub ? <span className="cx-city">{u.sub}</span> : null}
                  </small>
                </td>
                <td>
                  <Reporter c={c} />
                </td>
                <td className="cx-c-num">
                  <Evidence c={c} />
                </td>
                <td className="cx-nowrap">
                  {fmtDate(c.received)}
                  <small className="cx-sub">{c.intake.language === "hi" ? "Hindi" : "English"} · {fmtDuration(c.intake.duration_s)}</small>
                </td>
                <td>
                  <StatusPill s={c.status} />
                </td>
                <td className="cx-team">{teamLabel(c.assigned_team)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function Cards({ list }: { list: CaseRecord[] }) {
  return (
    <ul className="cx-cards">
      {list.map((c) => {
        const u = unitCell(c);
        return (
          <li key={c.ref}>
            <Link to={reportPath(c.ref)} className={`cx-card${c.filed_here ? " is-filed" : ""}`}>
              <div className="cx-card-top">
                <span className="cx-ref">{c.ref}</span>
                {c.filed_here ? <FiledHere /> : null}
                <StatusPill s={c.status} />
              </div>
              <b className="cx-card-title">{c.title}</b>
              <div className="cx-card-tags">
                <What c={c} />
                <PriorityBadge p={c.priority} />
                <Evidence c={c} />
              </div>
              <div className="cx-card-meta">
                <span>{u.main}</span>
                <span>{fmtDate(c.received)}</span>
              </div>
              <div className="cx-card-meta">
                <Reporter c={c} />
                <span>{teamLabel(c.assigned_team)}</span>
              </div>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

/* ---------- Page ---------- */

function initialFilters(params: URLSearchParams): CaseFilters {
  const seg = params.get("seg");
  const segment = (["ethics", "service", "hr", "all"] as Segment[]).includes(seg as Segment) ? (seg as Segment) : "ethics";
  return { ...EMPTY_FILTERS, segment };
}

export function Cases() {
  const all = useCases();
  const [params, setParams] = useSearchParams();
  const [f, setF] = useState<CaseFilters>(() => initialFilters(params));
  const [view, setView] = useState("");
  const [railOpen, setRailOpen] = useState(false);
  const set = (p: Partial<CaseFilters>) => {
    setF((cur) => ({ ...cur, ...p }));
    setView("");
  };

  useEffect(() => {
    document.title = "Case management · Sutrava Ethics Office";
  }, []);
  useEffect(() => {
    const cur = params.get("seg") ?? "ethics";
    if (cur !== f.segment) {
      const next = new URLSearchParams(params);
      if (f.segment === "ethics") next.delete("seg");
      else next.set("seg", f.segment);
      setParams(next, { replace: true });
    }
  }, [f.segment, params, setParams]);

  const list = useMemo(() => applyFilters(all, f, cityOf), [all, f]);
  const counts = useMemo(() => segmentCounts(all, f, cityOf), [all, f]);
  const pool = useMemo(() => (f.segment === "all" ? all : all.filter((c) => c.kind === f.segment)), [all, f.segment]);
  const tags = useMemo(() => allTags(pool), [pool]);
  const cities = useMemo(() => {
    const m = new Map<string, number>();
    for (const c of pool) {
      const city = cityOf(c);
      if (city) m.set(city, (m.get(city) ?? 0) + 1);
    }
    return [...m.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([c]) => c);
  }, [pool]);
  const cats = useMemo(() => byCategory(all.filter((c) => Date.parse(c.received) > Date.now() - 90 * DAY)), [all]);
  const weeks = useMemo(() => byWeek(all, 11), [all]);
  const nFilters = activeFilterCount(f);
  const clear = () => {
    setF((cur) => ({ ...EMPTY_FILTERS, segment: cur.segment, sort: cur.sort, dir: cur.dir }));
    setView("");
  };
  const pickView = (id: string) => {
    const v = VIEWS.find((x) => x.id === id);
    if (v) {
      setF(v.apply(f));
      setView(id);
    } else setView("");
  };

  return (
    <div className="cx">
      <header className="cx-top">
        <div className="cx-top-inner">
          <div className="cx-crumbs">
            <span className="cx-app">Ethics Office</span>
            <span className="cx-crumb-sep" aria-hidden>
              /
            </span>
            <h1>Case management</h1>
          </div>
          <div className="cx-officer">
            <span className="cx-avatar" aria-hidden>
              {OFFICER.initials}
            </span>
            <span>
              <b>{OFFICER.name}</b>
              <small>{OFFICER.role}</small>
            </span>
          </div>
        </div>
      </header>

      <div className="cx-body">
        <Kpis list={all} />

        <section className="cx-charts">
          <div className="cx-panel">
            <div className="cx-panel-head">
              <h2>Ethics cases by category</h2>
              <span>Last 90 days</span>
            </div>
            <CategoryBars rows={cats} onPick={(id) => set({ segment: "ethics", categories: [id] })} />
          </div>
          <div className="cx-panel">
            <div className="cx-panel-head">
              <h2>Contacts per week</h2>
              <span>Last 11 weeks, by outcome</span>
            </div>
            <WeeklyColumns weeks={weeks} />
          </div>
        </section>

        <nav className="cx-segs" aria-label="Segments">
          {SEGMENTS.map((s) => (
            <button
              key={s.id}
              type="button"
              className={f.segment === s.id ? "is-on" : ""}
              aria-current={f.segment === s.id ? "page" : undefined}
              onClick={() => set({ segment: s.id, ...(s.id === "service" || s.id === "hr" ? { categories: [], priorities: [] } : {}) })}
            >
              {s.label}
              <span className="cx-seg-n">{counts[s.id]}</span>
            </button>
          ))}
        </nav>

        <div className="cx-work">
          <aside className={`cx-rail${railOpen ? " is-open" : ""}`} aria-label="Filters">
            <div className="cx-rail-head">
              <b>Filters</b>
              {nFilters ? (
                <button type="button" className="cx-clear" onClick={clear}>
                  Clear {nFilters}
                </button>
              ) : null}
              <button type="button" className="cx-rail-close" onClick={() => setRailOpen(false)} aria-label="Close filters">
                <X size={18} />
              </button>
            </div>
            <FilterRail f={f} set={set} pool={pool} tags={tags} cities={cities} />
            <button type="button" className="cx-rail-done" onClick={() => setRailOpen(false)}>
              Show {list.length} {list.length === 1 ? "record" : "records"}
            </button>
          </aside>

          <section className="cx-main">
            <div className="cx-toolbar">
              <label className="cx-search">
                <Search size={15} aria-hidden />
                <span className="sr-only">Search cases</span>
                <input
                  type="search"
                  value={f.q}
                  placeholder="Search reference, title, unit, order number, tag"
                  onChange={(e) => set({ q: e.target.value })}
                />
              </label>
              <button type="button" className="cx-btn cx-filters-btn" onClick={() => setRailOpen(true)}>
                <Filter size={14} aria-hidden /> Filters{nFilters ? <span className="cx-seg-n">{nFilters}</span> : null}
              </button>
              <label className="cx-select">
                <span>View</span>
                <select value={view} onChange={(e) => pickView(e.target.value)}>
                  <option value="">Custom</option>
                  {VIEWS.map((v) => (
                    <option key={v.id} value={v.id}>
                      {v.label}
                    </option>
                  ))}
                </select>
              </label>
              <label className="cx-select">
                <span>Sort</span>
                <select
                  value={`${f.sort}:${f.dir}`}
                  onChange={(e) => {
                    const [sort, dir] = e.target.value.split(":") as [SortKey, "asc" | "desc"];
                    set({ sort, dir });
                  }}
                >
                  <option value="received:desc">Newest first</option>
                  <option value="received:asc">Oldest first</option>
                  <option value="priority:desc">Priority, highest first</option>
                  <option value="status:asc">Status, new first</option>
                  <option value="status:desc">Status, closed first</option>
                </select>
              </label>
              <button type="button" className="cx-btn" onClick={() => download(`sutrava-cases-${istDay(new Date().toISOString())}.csv`, csvOf(list))} disabled={!list.length}>
                <Download size={14} aria-hidden /> Export CSV
              </button>
            </div>
            <ActiveChips f={f} set={set} clear={clear} />
            <p className="cx-count" aria-live="polite">
              {list.length} of {f.segment === "all" ? all.length : pool.length} {SEGMENTS.find((s) => s.id === f.segment)?.label.toLowerCase()}
            </p>
            {list.length ? (
              <>
                <Table list={list} f={f} set={set} />
                <Cards list={list} />
              </>
            ) : (
              <div className="cx-empty">
                <b>No records match these filters.</b>
                <p>
                  {f.q ? `Nothing matches “${f.q}”. ` : ""}
                  {(() => {
                    const others = SEGMENTS.filter((s) => s.id !== f.segment && s.id !== "all" && counts[s.id] > 0);
                    return others.length
                      ? `Other segments have matches: ${others.map((s) => `${s.label} (${counts[s.id]})`).join(", ")}.`
                      : "Remove a filter or change the search.";
                  })()}
                </p>
                {nFilters || f.q ? (
                  <button type="button" className="cx-btn" onClick={() => {
                    clear();
                    set({ q: "" });
                  }}>
                    Clear filters and search
                  </button>
                ) : null}
              </div>
            )}
          </section>
        </div>
        <p className="cx-foot">
          Seeded records are illustrative. Reports filed from this browser are kept in this browser only.
        </p>
      </div>
    </div>
  );
}
