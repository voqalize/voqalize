import { Check, ChevronDown } from "lucide-react";
import { useState } from "react";
import { FIELDS } from "../graph";
import { fieldValue } from "../report";
import { isAnswered, visibleSteps } from "../rules";
import { useIntake } from "../store";

/**
 * The steps captured so far, each with its answer in short and clickable to
 * edit, then the current one, then only a count of what is left: the
 * workspace never shows the whole form. On a phone it folds into one line.
 */
export function ProgressRail() {
  const s = useIntake();
  const [open, setOpen] = useState(false);
  if (!s.track) return null;
  const steps = visibleSteps(s.track, s.answers).filter((x) => x !== "noted");
  const cur = steps.indexOf(s.step ?? "");
  const answered = (id: string) => (id === "evidence" ? s.evidence.length > 0 || !!s.evidenceNote.trim() : id === "review" ? !!s.filed : isAnswered(id, s.answers));
  const lastDone = steps.reduce((m, id, i) => (answered(id) ? i : m), -1);
  const upto = Math.max(cur, lastDone);
  const shown = steps.slice(0, upto + 1);
  const left = steps.length - shown.length;
  const done = steps.filter(answered).length;
  return (
    <nav className={`rail${open ? " is-open" : ""}`} aria-label="Your report so far">
      <button type="button" className="rail-fold" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span>
          {s.filed ? "All done" : `Step ${Math.max(1, cur + 1)} of ${steps.length}`}
          <span className="rail-fold-sub">{s.filed ? `Filed as ${s.filed.ref}` : FIELDS[s.step ?? ""]?.label}</span>
        </span>
        <ChevronDown size={16} aria-hidden />
      </button>
      <div className="rail-meter" aria-hidden>
        <span style={{ width: `${Math.round((done / Math.max(1, steps.length)) * 100)}%` }} />
      </div>
      <ol className="rail-list">
        {shown.map((id) => {
          const on = id === s.step;
          const ok = answered(id);
          const v = id === "review" ? "" : fieldValue(id, s);
          return (
            <li key={id}>
              <button
                type="button"
                className={`rail-item${on ? " is-current" : ""}${ok ? " is-done" : ""}`}
                aria-current={on ? "step" : undefined}
                data-stage-thing={`rail:${id}`}
                onClick={() => {
                  s.openStep(id);
                  setOpen(false);
                }}
              >
                <span className="rail-dot" aria-hidden>
                  {ok && !on ? <Check size={11} strokeWidth={3} /> : null}
                </span>
                <span className="rail-text">
                  <span className="rail-label">{FIELDS[id]?.label ?? id}</span>
                  {v ? <span className="rail-value">{v}</span> : on ? null : <span className="rail-value is-empty">Not answered</span>}
                </span>
              </button>
            </li>
          );
        })}
      </ol>
      {left > 0 ? <p className="rail-left">{left === 1 ? "One more step" : `${left} more steps`}, one at a time</p> : null}
    </nav>
  );
}
