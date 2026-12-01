import { Check } from "lucide-react";
import { CATEGORIES, categoryOf, issueLabel } from "../graph";
import { useIntake } from "../store";

/** What the concern is about: a card per category, then that category's issue types as chips. */
export function CategoryStep() {
  const category = useIntake((s) => s.answers.category as string | undefined);
  const issues = useIntake((s) => s.answers.issue_types as string[] | undefined) ?? [];
  const setCategory = useIntake((s) => s.setCategory);
  const toggleIssue = useIntake((s) => s.toggleIssue);
  const cat = categoryOf(category);
  return (
    <>
      <div className="category-grid" role="radiogroup" aria-labelledby="h-category" data-field="category">
        {CATEGORIES.map((c) => {
          const on = c.id === category;
          const types = c.issue_types.map(issueLabel);
          return (
            <button key={c.id} type="button" role="radio" aria-checked={on} className={`category-card${on ? " is-on" : ""}`} data-stage-thing={`category:${c.id}`} onClick={() => setCategory(c.id)}>
              <span className="category-name">
                {c.label}
                {on ? <Check size={15} strokeWidth={2.6} aria-hidden /> : null}
              </span>
              <span className="category-types">{types.length > 3 ? `${types.slice(0, 3).join(", ")} and more` : types.join(", ")}</span>
            </button>
          );
        })}
      </div>
      {cat && cat.issue_types.length > 1 ? (
        <div className="issue-block" data-stage-group>
          <p className="sub-q" id="h-issues">
            Which of these comes closest? Choose any that fit.
          </p>
          <div className="chips" role="group" aria-labelledby="h-issues">
            {cat.issue_types.map((t) => {
              const on = issues.includes(t);
              return (
                <button key={t} type="button" className={`chip${on ? " is-on" : ""}`} aria-pressed={on} data-stage-thing={`issue:${t}`} onClick={() => toggleIssue(t)}>
                  <span className="tick" aria-hidden>
                    {on ? <Check size={12} strokeWidth={3} /> : null}
                  </span>
                  {issueLabel(t)}
                </button>
              );
            })}
          </div>
        </div>
      ) : null}
    </>
  );
}
