import { useEffect, useState } from "react";
import type { Field } from "../graph";
import { groupIN, inrWords } from "../format";
import { useIntake } from "../store";

/** A rupee amount (Indian grouping, and the words: "1.5 lakh") or a count, with "rough figure". */
export function NumberStep({ field }: { field: Field }) {
  const value = useIntake((s) => s.answers[field.id] as number | undefined);
  const approx = useIntake((s) => s.approx[field.id] !== false);
  const setAnswer = useIntake((s) => s.setAnswer);
  const setApprox = useIntake((s) => s.setApprox);
  const money = field.step === "amount";
  const [text, setText] = useState(value != null ? groupIN(value) : "");
  // Follow the agent's fills.
  useEffect(() => {
    setText((t) => (Number(t.replace(/[^\d]/g, "")) === value ? t : value != null ? groupIN(value) : ""));
  }, [value]);
  return (
    <div className="number-step">
      <div className={`number-field${money ? " is-money" : ""}`}>
        {money ? (
          <span className="number-prefix" aria-hidden>
            ₹
          </span>
        ) : null}
        <input
          id={`f-${field.id}`}
          data-field={field.id}
          aria-labelledby={`h-${field.id}`}
          aria-describedby={`words-${field.id}`}
          inputMode="numeric"
          autoComplete="off"
          value={text}
          placeholder={money ? "1,50,000" : "0"}
          onChange={(e) => {
            const digits = e.target.value.replace(/[^\d]/g, "").slice(0, 12);
            setText(digits ? groupIN(Number(digits)) : "");
            setAnswer(field.id, digits ? Number(digits) : null);
          }}
        />
      </div>
      <p className="number-words" id={`words-${field.id}`} aria-live="polite">
        {value != null ? (money ? `${approx ? "About " : ""}${inrWords(value)} rupees` : `${approx ? "About " : ""}${value.toLocaleString("en-IN")} ${field.id === "data_count" || field.id === "safety_exposed" ? "people" : "workers"}`) : " "}
      </p>
      <div className="number-row">
        <label className="check">
          <input type="checkbox" checked={approx} onChange={(e) => setApprox(field.id, e.target.checked)} /> This is a rough figure
        </label>
        {value != null ? (
          <button type="button" className="link-btn" onClick={() => setAnswer(field.id, null)}>
            Clear, I don't know
          </button>
        ) : null}
      </div>
    </div>
  );
}
