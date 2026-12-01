/**
 * The intake room (`/speak-up`, CONTRACT.md "The intake room").
 *
 * It starts as a video call: the agent large and centred on a deep navy stage
 * (her still photo before the call, the live avatar in it), the EN / हिंदी
 * toggle, mute and end, and one confidentiality line. When a workspace opens
 * (the brain's `intake.begin`, or the visitor's "write your report instead"),
 * the room's two grid columns animate from `0fr 1fr` to `7fr 3fr` over about
 * 600 ms: the stage narrows into the right rail and the case workspace fades
 * in on the left. The face is not inside this component: it is the Shell's
 * one call element (`voice/CallTile.tsx`, stage mode), which follows the empty
 * `.room-face-slot` here every frame, so it rides the same transition and the
 * call never restarts. With reduced motion the change is immediate.
 *
 * On a phone the rail becomes a sticky top strip (face circle, name, state,
 * controls) with the workspace below.
 */
import { EyeOff, HandHeart, Lock, Mic, MicOff, PauseCircle, PhoneOff, ShieldAlert } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { FIELDS, TRACKS, type Track, trackLabel } from "../intake/graph";
import { ProgressRail } from "../intake/steps/ProgressRail";
import { StepView } from "../intake/steps/StepView";
import { Submitted } from "../intake/steps/Submitted";
import { visibleSteps } from "../intake/rules";
import { useIntake } from "../intake/store";
import { PERSONA } from "../persona";
import { type CallActivity, useCallUi } from "../voice/call";
import { LangToggle } from "../voice/LangToggle";

const PHONE = "(max-width: 760px)";
function usePhone() {
  const [phone, setPhone] = useState(() => typeof window !== "undefined" && window.matchMedia(PHONE).matches);
  useEffect(() => {
    const m = window.matchMedia(PHONE);
    const on = () => setPhone(m.matches);
    m.addEventListener("change", on);
    return () => m.removeEventListener("change", on);
  }, []);
  return phone;
}

const STATE_WORDS: Record<CallActivity, string> = {
  idle: "Available now",
  connecting: "Connecting…",
  listening: "Listening",
  thinking: "Thinking",
  speaking: "Speaking",
  error: "Could not connect",
};

export function SpeakUp() {
  const track = useIntake((s) => s.track);
  const split = !!track;
  const phone = usePhone();
  useEffect(() => {
    const prev = document.title;
    document.title = "Speak-Up Helpline · Sutrava";
    return () => {
      document.title = prev;
    };
  }, []);
  return (
    <div className={`room${split ? " is-split" : " is-centred"}`}>
      <section className="room-work" aria-label="Your report" aria-hidden={!split || undefined} inert={!split || undefined}>
        {split ? <Workspace /> : null}
      </section>
      <CallPanel split={split} strip={split && phone} />
    </div>
  );
}

function CallPanel({ split, strip }: { split: boolean; strip: boolean }) {
  const call = useCallUi();
  const begin = useIntake((s) => s.begin);
  const filed = useIntake((s) => s.filed);
  const state: CallActivity = call.error ? "error" : call.live ? call.state : "idle";
  const shown = call.muted && state === "listening" ? "Microphone off" : STATE_WORDS[state];
  return (
    <aside className={`room-call${strip ? " is-strip" : ""}`} data-stage-thing="call" aria-label={`Call with ${PERSONA.display_name}`}>
      <div className={`room-stage is-${state}${call.live ? " is-live" : ""}`}>
        {split ? null : (
          <p className="room-line">
            <Lock size={13} aria-hidden /> Sutrava Ethics &amp; Speak-Up Helpline
          </p>
        )}
        <div className="room-face">
          <div className="room-face-slot" />
        </div>
        <div className="room-who">
          <p className="room-name">{PERSONA.display_name}</p>
          <p className={`room-state is-${call.muted && state === "listening" ? "muted" : state}`} aria-live="polite">
            {call.error ? call.error : call.live ? shown : PERSONA.roles.speakup}
          </p>
        </div>
        <div className="room-controls">
          <LangToggle />
          {call.live ? (
            <>
              <button type="button" className="round-btn" aria-pressed={call.muted} aria-label={call.muted ? "Turn microphone on" : "Turn microphone off"} title={call.muted ? "Unmute" : "Mute"} onClick={() => call.toggleMute?.()}>
                {call.muted ? <MicOff size={18} /> : <Mic size={18} />}
              </button>
              <button type="button" className="round-btn is-end" aria-label="End the call" title="End call" onClick={() => call.end?.()}>
                <PhoneOff size={18} />
              </button>
            </>
          ) : (
            <button
              type="button"
              className="start-btn"
              disabled={!call.configured}
              title={call.configured ? undefined : "Voice is not switched on for this build"}
              onClick={() => call.begin?.()}
            >
              <Mic size={17} aria-hidden /> {split ? `Talk to ${PERSONA.display_name}` : "Start a confidential call"}
            </button>
          )}
        </div>
        {strip ? null : (
          <p className="room-private">
            {filed
              ? `Filed as ${filed.ref}. You can stay on the call with any question.`
              : split
              ? "Confidential. Nothing is filed until you press Submit."
              : `Confidential, in English or Hindi. You can stay anonymous, and nothing is filed until you press Submit.`}
          </p>
        )}
        {!split ? (
          <button type="button" className="write-instead" onClick={() => begin("ethics")}>
            or write your report instead
          </button>
        ) : null}
        {split && !strip ? (
          <ul className="room-promises">
            <li>
              <PauseCircle size={16} aria-hidden /> Skip any question, or pause, whenever you need.
            </li>
            <li>
              <EyeOff size={16} aria-hidden /> Nobody you name is told who reported it.
            </li>
            <li>
              <HandHeart size={16} aria-hidden /> Sutrava does not allow retaliation against anyone who speaks up in good faith.
            </li>
          </ul>
        ) : null}
        {!split && !call.configured && !call.live ? <p className="room-off">Voice is switched off in this build. Writing works fully.</p> : null}
      </div>
    </aside>
  );
}

function Workspace() {
  const s = useIntake();
  const track = s.track as Track;
  const steps = visibleSteps(track, s.answers);
  const step = s.step && (steps.includes(s.step) || s.step === "noted") ? s.step : (steps[0] ?? null);
  const i = steps.indexOf(step ?? "");
  const top = useRef<HTMLDivElement>(null);
  // A new step: bring its top into view on a phone (the strip stays put), focus its heading for keyboard and screen-reader users.
  useLayoutEffect(() => {
    if (!step) return;
    const h = document.getElementById(`h-${step}`);
    if (h && document.activeElement?.closest(".step-nav, .rail")) h.focus({ preventScroll: true });
  }, [step]);
  if (s.filed && s.filed.pin) {
    return (
      <div className="work" ref={top}>
        <Submitted filed={s.filed} />
      </div>
    );
  }
  const field = step ? FIELDS[step] : undefined;
  const lastBeforeEnd = steps[steps.length - 1];
  const nextIsEnd = steps[i + 1] === "review" || steps[i + 1] === "noted";
  const empty = field && !field.required && !s.answers[field.id] && !(field.id === "evidence" && (s.evidence.length || s.evidenceNote));
  const end = step === "review" || step === "noted" || step === lastBeforeEnd;
  return (
    <div className="work" ref={top}>
      <header className="work-head">
        <div>
          <h1 className="work-title">{track === "service" || track === "hr" ? "Your request" : "Your report"}</h1>
          <p className="work-sub">{track === "service" ? "A few details for our customer care team." : track === "hr" ? "A few details for our HR team." : "Nothing is sent until you press Submit."}</p>
        </div>
        <label className="track-pick">
          <span className="sr-only">Type of report</span>
          <select value={track} onChange={(e) => s.begin(e.target.value as Track)} disabled={!!s.filed}>
            {(Object.keys(TRACKS) as Track[]).map((t) => (
              <option key={t} value={t}>
                {trackLabel(t)}
              </option>
            ))}
          </select>
        </label>
      </header>
      {track === "danger" ? (
        <div className="danger" role="alert" data-stage-thing="danger">
          <ShieldAlert size={20} aria-hidden />
          <p>
            <strong>If anyone is in danger right now, call 112.</strong> Get to a safe place first. Your report can wait, and we'll take it as soon as you're ready.
          </p>
        </div>
      ) : null}
      <div className="work-grid">
        <ProgressRail />
        <div className="work-step">
          {step ? <StepView key={step} step={step} /> : null}
          {end ? (
            i > 0 && step !== "noted" ? (
              <div className="step-nav">
                <button type="button" className="btn is-ghost" onClick={s.back}>
                  Back
                </button>
              </div>
            ) : null
          ) : (
            <div className="step-nav">
              <button type="button" className="btn is-ghost" onClick={s.back} disabled={i <= 0}>
                Back
              </button>
              <button type="button" className="btn is-primary" onClick={s.next}>
                {empty ? "Skip" : nextIsEnd ? (track === "service" || track === "hr" ? "Continue" : "Review your report") : "Continue"}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
