/**
 * `?debug=1`: fire any Stage move by hand, with editable JSON arguments, through
 * the same `Moves` runtime the call uses (rings and all), and watch the state
 * events the page sends. Works with no call. "Fake a call" shows the call (the
 * room's face and controls, the floating tile) in any state without a client,
 * so mid-flow states can be seen and screenshotted.
 */
import { useState } from "react";
import { useIntake } from "../intake/store";
import { runByHand, useStageLog } from "../stage/host";
import { scene } from "../stage/scene.gen";
import { FAKE_STATES, type CallState, useFakeCall } from "./fake";

/** A worked example for every move in scene.json, on the company's real unit codes (data/company.json). */
export function examples(): Record<string, unknown> {
  return {
    "site.go": { page: "speakup" },
    "intake.show": { target: "evidence" },
    "intake.begin": { track: "ethics" },
    "intake.step": { step: "when" },
    "intake.category": { category: "posh", issue_types: ["sexual_harassment"] },
    "intake.choose": { field: "posh_nature", options: ["verbal", "online"] },
    "intake.text": { field: "description", text: "My line supervisor keeps making comments about how I dress and sends me messages late at night.", mode: "replace" },
    "intake.number": { field: "brib_amount", value: 150000, approx: true },
    "intake.when": { kind: "period", start: "2026-09", end: "2026-11", note: "most weeks since the new shift started" },
    "intake.where": { unit_code: "FAC-PNY", field: "where", note: "cutting floor, line 4" },
    "intake.person": { kind: "subject", role: "Line supervisor", unit_code: "FAC-PNY" },
    "intake.anonymity": { mode: "anonymous" },
    "intake.review": {
      title: "Repeated sexual remarks and late-night messages from a line supervisor at the Peenya factory",
      summary:
        "A factory employee reports that their line supervisor on the cutting floor has made repeated comments about their appearance since September 2026 and sends personal messages late at night. The reporter is the affected person and is safe now. They have screenshots of the messages and name one colleague who heard the remarks. They have not reported it before and would like not to report to this supervisor while it is looked into.",
      timeline: ["Sep 2026 | Remarks about appearance begin after the shift change", "Oct 2026 | Messages late at night on a personal number", "Nov 2026 | Remarks continue on the cutting floor"],
      statements: ["He says it in front of the line so everyone laughs.", "The messages come after eleven at night."],
      triage: ["Specific place, period and role of the person reported.", "Screenshots of messages exist.", "A named colleague heard the remarks."],
      next_steps: ["Internal Committee to acknowledge and open an inquiry.", "Consider interim separation of reporting line."],
      questions: ["Has the supervisor been the subject of earlier complaints?"],
    },
    "intake.noted": { summary: "The customer's order has not arrived ten days after the promised date and they would like an update.", order_ref: "SUT-4471920" },
  };
}

export function DebugConsole() {
  const ids = scene.spec.moves.map((m) => m.id);
  const [move, setMove] = useState<string>(ids[2] ?? ids[0]!);
  const [args, setArgs] = useState(() => JSON.stringify(examples()[ids[2] ?? ids[0]!], null, 1));
  const [err, setErr] = useState("");
  const [open, setOpen] = useState(true);
  const lines = useStageLog((s) => s.lines);
  if (!open) {
    return (
      <button type="button" className="debug-fab" onClick={() => setOpen(true)}>
        Stage
      </button>
    );
  }
  return (
    <div className="debug" role="region" aria-label="Debug console">
      <div className="debug-head">
        <b>Stage console</b>
        <span>
          <button type="button" onClick={() => useIntake.getState().reset()}>
            Reset report
          </button>{" "}
          <button type="button" onClick={() => setOpen(false)}>
            Hide
          </button>
        </span>
      </div>
      <FakeCall />
      <select
        aria-label="Move"
        value={move}
        onChange={(e) => {
          setMove(e.target.value);
          setArgs(JSON.stringify(examples()[e.target.value] ?? {}, null, 1));
        }}
      >
        {ids.map((id) => (
          <option key={id}>{id}</option>
        ))}
      </select>
      <textarea aria-label="Arguments" value={args} onChange={(e) => setArgs(e.target.value)} rows={6} spellCheck={false} />
      {err ? <p className="debug-err">{err}</p> : null}
      <button
        type="button"
        className="debug-run"
        data-debug-run
        onClick={() => {
          try {
            const parsed = JSON.parse(args);
            setErr("");
            void runByHand(move, parsed);
          } catch (e) {
            setErr(String(e));
          }
        }}
      >
        Run move
      </button>
      <ol className="debug-log">
        {[...lines]
          .reverse()
          .slice(0, 14)
          .map((l, i) => (
            <li key={i} className={`is-${l.kind}`}>
              {l.text}
            </li>
          ))}
      </ol>
    </div>
  );
}

/** Fake a call (no client): the room shows the call's face and controls, in any state. */
function FakeCall() {
  const fake = useFakeCall();
  return (
    <div className="debug-fake">
      <label>
        <input type="checkbox" checked={fake.on} onChange={(e) => useFakeCall.setState({ on: e.target.checked })} data-fake-call /> Fake a call
      </label>
      <select value={fake.state} onChange={(e) => useFakeCall.setState({ state: e.target.value as CallState })} aria-label="Fake call state" disabled={!fake.on}>
        {FAKE_STATES.map((s) => (
          <option key={s} value={s}>
            {s}
          </option>
        ))}
      </select>
    </div>
  );
}
