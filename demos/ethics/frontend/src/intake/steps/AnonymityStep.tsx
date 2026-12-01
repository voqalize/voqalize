import { EyeOff, Lock, ShieldCheck, UserRound } from "lucide-react";
import { ANONYMITY, type Anonymity } from "../graph";
import { useIntake } from "../store";

const ICONS: Record<Anonymity, typeof UserRound> = { named: UserRound, confidential: ShieldCheck, anonymous: EyeOff };

/**
 * Three dignified choices with what each means. For named or confidential the
 * visitor types their own name and contact: the agent never fills, asks for or
 * reads these, and only "gave a name and contact" ever leaves the page (X9).
 */
export function AnonymityStep() {
  const mode = useIntake((s) => s.answers.anonymity as Anonymity | undefined);
  const contact = useIntake((s) => s.contact);
  const { setAnonymity, setContact } = useIntake.getState();
  return (
    <div className="anonymity-step" data-field="anonymity">
      <div className="anon-cards" role="radiogroup" aria-labelledby="h-anonymity">
        {ANONYMITY.map((a) => {
          const Icon = ICONS[a.id];
          const on = mode === a.id;
          return (
            <button key={a.id} type="button" role="radio" aria-checked={on} className={`anon-card${on ? " is-on" : ""}`} data-stage-thing={`anonymity:${a.id}`} onClick={() => setAnonymity(a.id)}>
              <Icon size={20} aria-hidden />
              <span className="anon-label">{a.label}</span>
              <span className="anon-detail">{a.detail}</span>
            </button>
          );
        })}
      </div>
      {mode === "named" || mode === "confidential" ? (
        <fieldset className="contact-fields">
          <legend>Your details</legend>
          <p className="contact-note">
            <Lock size={13} aria-hidden /> Only you type these. They go into your report and nowhere else{mode === "confidential" ? "; investigators will not see them" : ""}.
          </p>
          <div className="form-grid">
            <label className="field">
              <span>Name</span>
              <input type="text" autoComplete="name" value={contact.name} onChange={(e) => setContact({ name: e.target.value })} />
            </label>
            <label className="field">
              <span>Email</span>
              <input type="email" autoComplete="email" value={contact.email} onChange={(e) => setContact({ email: e.target.value })} />
            </label>
            <label className="field">
              <span>Phone</span>
              <input type="tel" autoComplete="tel" inputMode="tel" value={contact.phone} onChange={(e) => setContact({ phone: e.target.value })} />
            </label>
          </div>
        </fieldset>
      ) : mode === "anonymous" ? (
        <p className="contact-note is-anon">
          <Lock size={13} aria-hidden /> You will get a case reference and a PIN to follow up. Nobody needs your name.
        </p>
      ) : null}
    </div>
  );
}
