import { CheckCircle2 } from "lucide-react";
import { Link } from "react-router-dom";
import { PERSONA } from "../../persona";
import { fileNote } from "../report";
import { useIntake } from "../store";

/** Customer care and HR: a gentle "noted, passed to the team" with a reference. Never "wrong line". */
export function NotedStep() {
  const s = useIntake();
  const team = s.track === "hr" ? "HR team" : "customer care team";
  if (!s.filed) {
    return (
      <div className="noted is-pending" data-stage-thing="noted">
        <p className="step-ask">When you're ready, {PERSONA.display_name} passes this to our {team}, who will reach out to you.</p>
        <button type="button" className="btn is-primary" onClick={() => fileNote()}>
          Pass it to the {team}
        </button>
      </div>
    );
  }
  return (
    <div className="noted" data-stage-thing="noted" aria-live="polite">
      <CheckCircle2 size={26} aria-hidden className="noted-icon" />
      <h2 className="step-title">Noted. We've passed this to the {team}.</h2>
      <p className="step-ask">{s.filed.summary}</p>
      <div className="credential is-inline" data-stage-thing="reference">
        <p className="credential-label">Reference</p>
        <p className="credential-value">{s.filed.ref}</p>
      </div>
      <p>The {team} will get in touch with you. Quote this reference if you contact them.</p>
      <Link className="link-btn" to={`/cases/case?ref=${encodeURIComponent(s.filed.ref)}`}>
        See the record in the case console
      </Link>
    </div>
  );
}
