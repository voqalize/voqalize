import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";
import { TEAMS, priorityInfo } from "../graph";
import type { Filed } from "../store";

function CopyValue({ label, value, thing }: { label: string; value: string; thing: string }) {
  const [done, setDone] = useState(false);
  return (
    <div className="credential" data-stage-thing={thing}>
      <p className="credential-label">{label}</p>
      <p className="credential-value">{value}</p>
      <button
        type="button"
        className="copy-btn"
        aria-label={`Copy the ${label.toLowerCase()}`}
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value);
            setDone(true);
            setTimeout(() => setDone(false), 1800);
          } catch {
            /* clipboard blocked: the value is on screen to note down */
          }
        }}
      >
        {done ? <Check size={15} aria-hidden /> : <Copy size={15} aria-hidden />} {done ? "Copied" : "Copy"}
      </button>
    </div>
  );
}

/** After Submit: the reference and PIN, large, to note down, and what happens next. */
export function Submitted({ filed }: { filed: Filed }) {
  const prio = priorityInfo(filed.priority as never);
  return (
    <div className="submitted" aria-live="polite">
      <div className="submitted-head">
        <span className="seal" aria-hidden>
          <Check size={22} strokeWidth={2.6} />
        </span>
        <div>
          <h2 className="step-title">Your report is with the Ethics Office</h2>
          <p className="step-ask">Thank you for speaking up. It takes courage, and it helps.</p>
        </div>
      </div>
      <div className="credentials" data-stage-group>
        <CopyValue label="Case reference" value={filed.ref} thing="reference" />
        {filed.pin ? <CopyValue label="Follow-up PIN" value={filed.pin} thing="pin" /> : null}
      </div>
      <p className="note-down">Note these down now. The PIN is shown only this once, and it is how you follow up without giving your name.</p>
      <section className="next">
        <h3>What happens next</h3>
        <ol>
          <li>
            Your report goes to {filed.routing?.length ? listOf(filed.routing.map((t) => `the ${TEAMS[t]?.label ?? t}`)) : "the Ethics Committee"}
            {prio ? `. ${prio.sla}.` : "."}
          </li>
          <li>They look into it confidentially. Nobody you named is told who reported it.</li>
          <li>To add something or ask for an update, come back to Speak up with your reference and PIN, or write to the Ethics Office.</li>
        </ol>
      </section>
      <Link className="btn is-quiet" to={`/cases/case?ref=${encodeURIComponent(filed.ref)}`}>
        See it in the case console
      </Link>
      <p className="muted small">The console is the Ethics Office's view, shown here so you can see what they receive.</p>
    </div>
  );
}

/** "a", "a and b", "a, b and c". */
function listOf(xs: string[]): string {
  return xs.length < 2 ? (xs[0] ?? "") : `${xs.slice(0, -1).join(", ")} and ${xs[xs.length - 1]}`;
}
