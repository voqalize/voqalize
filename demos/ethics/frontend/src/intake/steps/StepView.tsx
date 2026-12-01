import { PenLine } from "lucide-react";
import { stillUrl } from "../../voice/Face";
import { PERSONA } from "../../persona";
import { type Field, FIELDS } from "../graph";
import { useIntake } from "../store";
import { AnonymityStep } from "./AnonymityStep";
import { CategoryStep } from "./CategoryStep";
import { ChoiceStep } from "./ChoiceStep";
import { DateStep } from "./DateStep";
import { EvidenceStep } from "./EvidenceStep";
import { NotedStep } from "./NotedStep";
import { NumberStep } from "./NumberStep";
import { PeopleStep } from "./PeopleStep";
import { PlaceStep } from "./PlaceStep";
import { ReviewStep } from "./ReviewStep";
import { TextStep } from "./TextStep";

function Body({ field }: { field: Field }) {
  switch (field.step) {
    case "text":
      return <TextStep field={field} />;
    case "category":
      return <CategoryStep />;
    case "choice":
    case "multi":
      return <ChoiceStep field={field} />;
    case "amount":
    case "number":
      return <NumberStep field={field} />;
    case "date":
      return <DateStep />;
    case "place":
      return <PlaceStep field={field} />;
    case "people":
      return <PeopleStep />;
    case "evidence":
      return <EvidenceStep />;
    case "anonymity":
      return <AnonymityStep />;
    case "review":
      return <ReviewStep />;
    case "noted":
      return <NotedStep />;
  }
}

const HEADINGS: Record<string, string> = { review: "Check your report", noted: "Noted" };

/** The one step on screen: its question as the agent asks it, the input, and a note when the agent filled it. */
export function StepView({ step }: { step: string }) {
  const field = FIELDS[step];
  const by = useIntake((s) => s.filledBy[step]);
  if (!field) return null;
  const ask = field.ask && !field.ask.startsWith("(") ? field.ask : "";
  const quiet = field.step === "noted";
  return (
    <section className={`step is-${field.step}`} data-stage-thing={`step:${step}`} data-stage-group aria-labelledby={`h-${step}`}>
      {quiet ? null : (
        <header className="step-head">
          <h2 className="step-title" id={`h-${step}`} tabIndex={-1}>
            {HEADINGS[step] ?? field.label}
            {field.required || field.step === "review" ? null : <span className="optional">optional</span>}
          </h2>
          {ask ? (
            <p className="step-ask">
              {stillUrl ? <img src={stillUrl} alt="" className="ask-face" /> : null}
              <span>
                <span className="sr-only">{PERSONA.display_name} asks: </span>
                {ask}
              </span>
            </p>
          ) : null}
        </header>
      )}
      <Body field={field} />
      {field.hint ? (
        <p className="step-hint" id={`hint-${step}`}>
          {field.hint}
        </p>
      ) : null}
      {by === "agent" && field.step !== "review" ? (
        <p className="filled-by">
          <PenLine size={13} aria-hidden /> {PERSONA.display_name} filled this from what you said. Change anything that isn't right.
        </p>
      ) : null}
    </section>
  );
}
