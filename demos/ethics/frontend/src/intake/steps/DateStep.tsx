import { WHEN_KINDS } from "../graph";
import { type WhenValue, useIntake } from "../store";

/**
 * When: a single date (or just its month), a period, still going on, or "I
 * don't remember exactly". Month precision is the default for a period and for
 * "since"; a single date can be a day or a month.
 */
export function DateStep() {
  const when = useIntake((s) => s.answers.when as WhenValue | undefined);
  const setAnswer = useIntake((s) => s.setAnswer);
  const kind = when?.kind;
  const set = (patch: Partial<WhenValue>) => {
    const next = { ...(when ?? { kind: "date" }), ...patch } as WhenValue;
    for (const k of ["start", "end", "note"] as const) if (!next[k]) delete next[k];
    if (next.kind !== "period") delete next.end;
    setAnswer("when", next);
  };
  const dayMode = kind === "date" && (when?.start?.length ?? 10) === 10;
  return (
    <div className="date-step" data-field="when">
      <div className="segmented" role="radiogroup" aria-labelledby="h-when">
        {WHEN_KINDS.map((k) => (
          <button key={k.id} type="button" role="radio" aria-checked={kind === k.id} className={`seg${kind === k.id ? " is-on" : ""}`} data-stage-thing={`option:when:${k.id}`} onClick={() => set({ kind: k.id as WhenValue["kind"] })}>
            {k.label}
          </button>
        ))}
      </div>
      {kind === "date" ? (
        <div className="date-row">
          <label className="field">
            <span>{dayMode ? "Date" : "Month"}</span>
            <input type={dayMode ? "date" : "month"} max={today(dayMode)} value={when?.start ?? ""} onChange={(e) => set({ start: e.target.value })} />
          </label>
          <button type="button" className="link-btn" onClick={() => set({ start: dayMode ? when?.start?.slice(0, 7) || thisMonth() : `${when?.start || thisMonth()}-01` })}>
            {dayMode ? "I only know the month" : "I know the exact day"}
          </button>
        </div>
      ) : null}
      {kind === "period" ? (
        <div className="date-row">
          <label className="field">
            <span>From</span>
            <input type="month" max={thisMonth()} value={when?.start?.slice(0, 7) ?? ""} onChange={(e) => set({ start: e.target.value })} />
          </label>
          <label className="field">
            <span>To</span>
            <input type="month" max={thisMonth()} min={when?.start?.slice(0, 7)} value={when?.end?.slice(0, 7) ?? ""} onChange={(e) => set({ end: e.target.value })} />
          </label>
        </div>
      ) : null}
      {kind === "ongoing" ? (
        <div className="date-row">
          <label className="field">
            <span>Since (if you know)</span>
            <input type="month" max={thisMonth()} value={when?.start?.slice(0, 7) ?? ""} onChange={(e) => set({ start: e.target.value })} />
          </label>
        </div>
      ) : null}
      {kind ? (
        <label className="field is-wide">
          <span>{kind === "unsure" ? "Roughly when, in your words" : "Anything about the timing (optional)"}</span>
          <input type="text" value={when?.note ?? ""} placeholder={kind === "unsure" ? "Around Diwali, early last year…" : "Every Saturday, after the night shift…"} onChange={(e) => set({ note: e.target.value })} />
        </label>
      ) : null}
    </div>
  );
}

const thisMonth = () => new Date().toISOString().slice(0, 7);
const today = (day: boolean) => (day ? new Date().toISOString().slice(0, 10) : thisMonth());
