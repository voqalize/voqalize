import { AlertCircle, Loader2, Send } from "lucide-react";
import { useState } from "react";
import { PERSONA } from "../../persona";
import { FIELDS, TEAMS, priorityInfo } from "../graph";
import { composedSummary, composedTitle, fieldValue, parseTimeline, submitReport } from "../report";
import { missingRequired, priorityOf, routingOf, visibleSteps } from "../rules";
import { useIntake } from "../store";

/**
 * Review: the agent's write-up (or, with no call, a plain summary of the
 * fields), the computed priority and routing, every captured answer with an
 * Edit link, and Submit, which only the visitor presses.
 */
export function ReviewStep() {
  const s = useIntake();
  const [busy, setBusy] = useState(false);
  const track = s.track!;
  const r = s.review;
  const prio = priorityOf(track, s.answers);
  const route = routingOf(track, s.answers);
  const missing = missingRequired(track, s.answers);
  const steps = visibleSteps(track, s.answers).filter((x) => x !== "review");
  const info = priorityInfo(prio.priority ?? undefined);
  return (
    <div className="review" data-stage-thing="review">
      <article className="writeup" data-stage-group>
        <p className="writeup-by">{r ? `Written up by ${PERSONA.display_name} from your call. Change anything below that isn't right.` : "A plain summary of your answers. Edit any answer below."}</p>
        <h3 className="writeup-title">{r?.title || composedTitle(s)}</h3>
        <p className="writeup-summary">{r?.summary || composedSummary(s)}</p>
        {r?.timeline.length ? (
          <section>
            <h4>Timeline</h4>
            <ol className="timeline">
              {parseTimeline(r.timeline).map((t, i) => (
                <li key={i}>
                  <span className="t-when">{t.when}</span>
                  <span className="t-what">{t.what}</span>
                </li>
              ))}
            </ol>
          </section>
        ) : null}
        {r?.statements?.length ? (
          <section>
            <h4>In your words</h4>
            {r.statements.map((q, i) => (
              <blockquote key={i}>{q}</blockquote>
            ))}
          </section>
        ) : null}
        {r?.triage.length ? (
          <section>
            <h4>Why this needs looking into</h4>
            <ul className="bullets">
              {r.triage.map((t, i) => (
                <li key={i}>{t}</li>
              ))}
            </ul>
          </section>
        ) : null}
        {r?.next_steps.length ? (
          <section>
            <h4>What the investigators may do first</h4>
            <ul className="bullets">
              {r.next_steps.map((t, i) => (
                <li key={i}>{t}</li>
              ))}
            </ul>
          </section>
        ) : null}
      </article>

      <div className="triage-strip">
        {prio.priority ? (
          <div className={`prio is-${prio.priority}`}>
            <span className="prio-dot" aria-hidden />
            <div>
              <p className="prio-label">{info?.label} priority</p>
              <p className="prio-sla">{info?.sla}. {prio.reasons[0]}.</p>
            </div>
          </div>
        ) : null}
        {route.routing.length ? (
          <div className="routing">
            <p className="routing-label">Goes to</p>
            <p className="routing-teams">{route.routing.map((t) => TEAMS[t]?.label ?? t).join(", ")}</p>
          </div>
        ) : null}
      </div>

      <dl className="answers">
        {steps.map((id) => {
          const v = fieldValue(id, s);
          const need = missing.includes(id);
          return (
            <div key={id} className={`answer${need ? " is-missing" : ""}`}>
              <dt>{FIELDS[id]?.label ?? id}</dt>
              <dd>{v || (need ? "Needed before you submit" : "Not given")}</dd>
              <button type="button" className="link-btn" onClick={() => s.openStep(id)} aria-label={`Edit ${FIELDS[id]?.label ?? id}`}>
                Edit
              </button>
            </div>
          );
        })}
        {s.answers.anonymity && s.answers.anonymity !== "anonymous" ? (
          <div className="answer">
            <dt>Your details</dt>
            <dd>{[s.contact.name, s.contact.email, s.contact.phone].filter((x) => x.trim()).join(", ") || "Not given"}</dd>
            <button type="button" className="link-btn" onClick={() => s.openStep("anonymity")}>
              Edit
            </button>
          </div>
        ) : null}
      </dl>

      <div className="submit-bar">
        {missing.length ? (
          <p className="submit-note is-missing">
            <AlertCircle size={15} aria-hidden /> Answer {missing.length === 1 ? "one more question" : `${missing.length} more questions`} to submit: {missing.map((m) => FIELDS[m]?.label ?? m).join(", ")}.
          </p>
        ) : (
          <p className="submit-note">Nothing is sent until you press Submit. Only you can press it.</p>
        )}
        <button
          type="button"
          className="btn is-primary is-large"
          data-stage-thing="submit"
          disabled={!!missing.length || busy}
          onClick={async () => {
            setBusy(true);
            try {
              await submitReport();
            } finally {
              setBusy(false);
            }
          }}
        >
          {busy ? <Loader2 size={17} className="spin" aria-hidden /> : <Send size={17} aria-hidden />} Submit report
        </button>
      </div>
    </div>
  );
}
