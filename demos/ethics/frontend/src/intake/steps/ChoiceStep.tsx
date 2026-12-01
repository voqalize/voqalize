import { Check } from "lucide-react";
import type { Field } from "../graph";
import { fieldShown } from "../rules";
import { useIntake } from "../store";
import { TextStep } from "./TextStep";
import { DECLINE, FIELDS, INLINE } from "../graph";

/**
 * One choice (cards, or chips when there are many) or several (chips that
 * tick). Each option is `option:<field>:<id>` for the agent's ring. A step
 * that hosts an inline field (reported_before → reported_outcome) shows it
 * below once it applies.
 */
export function ChoiceStep({ field }: { field: Field }) {
  const value = useIntake((s) => s.answers[field.id]);
  const toggle = useIntake((s) => s.toggleOption);
  const track = useIntake((s) => s.track);
  const answers = useIntake((s) => s.answers);
  const multi = field.step === "multi";
  const chosen = multi ? ((value as string[] | undefined) ?? []) : value ? [String(value)] : [];
  const asCards = !multi && field.options.length <= 6;
  const inline = INLINE[field.id];
  const showInline = inline && fieldShown(inline, track, answers);
  return (
    <>
      <div
        className={asCards ? "choice-cards" : "chips"}
        role={multi ? "group" : "radiogroup"}
        aria-labelledby={`h-${field.id}`}
        data-field={field.id}
        onKeyDown={multi ? undefined : (e) => arrowKeys(e, field, chosen[0], (id) => toggle(field.id, id))}
      >
        {field.options.map((o) => {
          const on = chosen.includes(o.id);
          return (
            <button
              key={o.id}
              type="button"
              className={`${asCards ? "choice-card" : "chip"}${on ? " is-on" : ""}`}
              role={multi ? undefined : "radio"}
              aria-checked={multi ? undefined : on}
              aria-pressed={multi ? on : undefined}
              tabIndex={multi || on || (!chosen.length && o === field.options[0]) ? 0 : -1}
              data-stage-thing={`option:${field.id}:${o.id}`}
              onClick={() => toggle(field.id, o.id)}
            >
              <span className={multi ? "tick" : "radio"} aria-hidden>
                {on ? <Check size={12} strokeWidth={3} /> : null}
              </span>
              <span className="choice-label">{o.label}</span>
            </button>
          );
        })}
      </div>
      {field.required ? (
        <button
          type="button"
          className={`decline${chosen.includes(DECLINE.id) ? " is-on" : ""}`}
          aria-pressed={chosen.includes(DECLINE.id)}
          data-stage-thing={`option:${field.id}:${DECLINE.id}`}
          onClick={() => toggle(field.id, DECLINE.id)}
        >
          {DECLINE.label}
        </button>
      ) : null}
      {showInline && FIELDS[inline] ? (
        <div className="inline-field">
          <label htmlFor={`f-${inline}`} id={`h-${inline}`}>
            {FIELDS[inline]!.label} <span className="optional">optional</span>
          </label>
          <TextStep field={FIELDS[inline]!} rows={3} />
        </div>
      ) : null}
    </>
  );
}

/** Arrow keys move a single choice, as a radio group does. */
function arrowKeys(e: React.KeyboardEvent, field: Field, current: string | undefined, pick: (id: string) => void) {
  const keys = ["ArrowDown", "ArrowRight", "ArrowUp", "ArrowLeft"];
  if (!keys.includes(e.key)) return;
  e.preventDefault();
  const ids = field.options.map((o) => o.id);
  const i = Math.max(0, ids.indexOf(current ?? ""));
  const d = e.key === "ArrowDown" || e.key === "ArrowRight" ? 1 : -1;
  const next = ids[(i + d + ids.length) % ids.length]!;
  pick(next);
  requestAnimationFrame(() => (e.currentTarget.querySelector(`[data-stage-thing="option:${field.id}:${next}"]`) as HTMLElement | null)?.focus());
}
