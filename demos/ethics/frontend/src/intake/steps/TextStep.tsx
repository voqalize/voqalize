import { useIntake } from "../store";
import type { Field } from "../graph";

/** Free text: the agent fills it from speech, the visitor types or corrects it any time. */
export function TextStep({ field, rows }: { field: Field; rows?: number }) {
  const value = useIntake((s) => (s.answers[field.id] as string | undefined) ?? "");
  const setAnswer = useIntake((s) => s.setAnswer);
  const long = field.id === "description" || field.id === "outcome";
  return (
    <textarea
      className={`text-input${long ? " is-long" : ""}`}
      id={`f-${field.id}`}
      data-field={field.id}
      aria-labelledby={`h-${field.id}`}
      aria-describedby={field.hint ? `hint-${field.id}` : undefined}
      rows={rows ?? (long ? 7 : 3)}
      value={value}
      placeholder={field.id === "description" ? "Start anywhere. What happened, who was involved, what you saw or heard." : field.id === "order_ref" ? "SUT-" : "Type here"}
      onChange={(e) => setAnswer(field.id, e.target.value)}
    />
  );
}
