/**
 * The console's two hand-made SVG charts: ethics cases by category (horizontal
 * bars) and contacts per week by kind (stacked columns). Sized by a viewBox and
 * scaled to the panel; labels are HTML-sized text inside the SVG.
 */
import type { WeekBucket } from "./filters";
import { categoryShort } from "./labels";

export function CategoryBars({ rows, onPick }: { rows: { id: string; n: number }[]; onPick?: (id: string) => void }) {
  if (!rows.length) return <p className="cx-chart-empty">No ethics cases in this period.</p>;
  const max = Math.max(...rows.map((r) => r.n));
  const total = rows.reduce((t, r) => t + r.n, 0);
  return (
    <ul className="cx-bars" aria-label="Ethics cases by category">
      {rows.map((r) => (
        <li key={r.id}>
          <button type="button" onClick={() => onPick?.(r.id)} title={`Filter to ${categoryShort(r.id)}`}>
            <span className="cx-bars-label">{categoryShort(r.id)}</span>
            <span className="cx-bars-track">
              <span className="cx-bars-fill" style={{ width: `${(r.n / max) * 100}%` }} />
            </span>
            <span className="cx-bars-n">
              {r.n}
              <small>{Math.round((r.n / total) * 100)}%</small>
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
function weekLabel(ms: number): string {
  const d = new Date(ms + 5.5 * 3600_000);
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
}

export function WeeklyColumns({ weeks }: { weeks: WeekBucket[] }) {
  const W = 720;
  const H = 150;
  const padL = 26;
  const padB = 22;
  const padT = 8;
  const max = Math.max(4, ...weeks.map((w) => w.ethics + w.service + w.hr));
  const step = Math.ceil(max / 4);
  const top = step * 4;
  const plotH = H - padB - padT;
  const colW = (W - padL) / weeks.length;
  const barW = Math.min(30, colW * 0.6);
  const y = (v: number) => padT + plotH - (v / top) * plotH;
  return (
    <figure className="cx-weekly">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Contacts per week by kind">
        {[0, 1, 2, 3, 4].map((i) => (
          <g key={i}>
            <line x1={padL} x2={W} y1={y(i * step)} y2={y(i * step)} className={i === 0 ? "cx-axis" : "cx-grid"} />
            <text x={padL - 6} y={y(i * step) + 4} textAnchor="end" className="cx-tick">
              {i * step}
            </text>
          </g>
        ))}
        {weeks.map((w, i) => {
          const x = padL + i * colW + (colW - barW) / 2;
          let acc = 0;
          const seg = (k: "ethics" | "hr" | "service") => {
            const v = w[k];
            if (!v) return null;
            const y1 = y(acc + v);
            const h = y(acc) - y1;
            acc += v;
            return <rect key={k} x={x} y={y1} width={barW} height={Math.max(0, h - 1)} className={`cx-col-${k}`} rx={1.5} />;
          };
          const total = w.ethics + w.service + w.hr;
          return (
            <g key={w.start}>
              <title>{`Week of ${weekLabel(w.start)}: ${total} contacts (${w.ethics} ethics, ${w.hr} HR, ${w.service} customer care)`}</title>
              {seg("ethics")}
              {seg("hr")}
              {seg("service")}
              {i % 2 === (weeks.length - 1) % 2 ? (
                <text x={x + barW / 2} y={H - 6} textAnchor="middle" className="cx-tick">
                  {weekLabel(w.start)}
                </text>
              ) : null}
            </g>
          );
        })}
      </svg>
      <figcaption className="cx-legend">
        <span>
          <i className="cx-col-ethics" /> Ethics
        </span>
        <span>
          <i className="cx-col-hr" /> HR grievance
        </span>
        <span>
          <i className="cx-col-service" /> Customer care
        </span>
      </figcaption>
    </figure>
  );
}
