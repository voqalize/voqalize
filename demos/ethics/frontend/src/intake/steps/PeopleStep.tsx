import { Pencil, Plus, Trash2, UserRound } from "lucide-react";
import { useState } from "react";
import { UNITS, unitLabel } from "../../data/company";
import { PERSON_KINDS } from "../graph";
import { type Person, type PersonKind, useIntake } from "../store";

const KIND_WORD: Record<PersonKind, string> = { subject: "Person reported", witness: "Witness", affected: "Affected person" };
type Draft = { id?: string; kind: PersonKind; role: string; name: string; unit_code: string; note: string };
const NONE: Person[] = [];
const blank: Draft = { kind: "subject", role: "", name: "", unit_code: "", note: "" };

/** People involved: cards (name optional, role, unit, kind); add, edit, remove; or "no one else". */
export function PeopleStep() {
  const people = useIntake((s) => s.answers.people as Person[] | undefined) ?? NONE;
  const none = useIntake((s) => s.answers.people_none === true);
  const { upsertPerson, removePerson, setPeopleNone } = useIntake.getState();
  const [draft, setDraft] = useState<Draft | null>(people.length ? null : { ...blank });
  const save = () => {
    if (!draft || !draft.role.trim()) return;
    upsertPerson({ id: draft.id, kind: draft.kind, role: draft.role.trim(), name: draft.name.trim() || undefined, unit_code: draft.unit_code || undefined, note: draft.note.trim() || undefined });
    setDraft(null);
  };
  return (
    <div className="people-step" data-field="people">
      {people.length ? (
        <ul className="people-list">
          {people.map((p, i) => (
            <li key={p.id} className={`person-card is-${p.kind}`} data-stage-thing={`person:${i}`}>
              <span className="person-avatar" aria-hidden>
                <UserRound size={18} />
              </span>
              <div className="person-text">
                <p className="person-name">
                  {p.name || p.role}
                  <span className={`kind-tag is-${p.kind}`}>{KIND_WORD[p.kind]}</span>
                </p>
                <p className="person-meta">{[p.name ? p.role : null, p.unit_code ? unitLabel(p.unit_code) : null, p.note].filter(Boolean).join(". ")}</p>
              </div>
              <div className="person-actions">
                <button type="button" className="icon-btn" aria-label={`Edit ${p.name || p.role}`} onClick={() => setDraft({ id: p.id, kind: p.kind, role: p.role, name: p.name ?? "", unit_code: p.unit_code ?? "", note: p.note ?? "" })}>
                  <Pencil size={15} />
                </button>
                <button type="button" className="icon-btn" aria-label={`Remove ${p.name || p.role}`} onClick={() => removePerson(p.id)}>
                  <Trash2 size={15} />
                </button>
              </div>
            </li>
          ))}
        </ul>
      ) : null}
      {draft ? (
        <form
          className="person-form"
          onSubmit={(e) => {
            e.preventDefault();
            save();
          }}
        >
          <div className="segmented is-small" role="radiogroup" aria-label="This person is">
            {PERSON_KINDS.map((k) => (
              <button key={k.id} type="button" role="radio" aria-checked={draft.kind === k.id} className={`seg${draft.kind === k.id ? " is-on" : ""}`} onClick={() => setDraft({ ...draft, kind: k.id as PersonKind })}>
                {k.label}
              </button>
            ))}
          </div>
          <div className="form-grid">
            <label className="field">
              <span>Role</span>
              <input type="text" required value={draft.role} placeholder="Line supervisor, store manager…" onChange={(e) => setDraft({ ...draft, role: e.target.value })} />
            </label>
            <label className="field">
              <span>Name (optional)</span>
              <input type="text" autoComplete="off" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
            </label>
            <label className="field">
              <span>Where they work (optional)</span>
              <select value={draft.unit_code} onChange={(e) => setDraft({ ...draft, unit_code: e.target.value })}>
                <option value="">Not sure</option>
                {UNITS.map((u) => (
                  <option key={u.code} value={u.code}>
                    {u.name}, {u.city}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>Note (optional)</span>
              <input type="text" value={draft.note} onChange={(e) => setDraft({ ...draft, note: e.target.value })} />
            </label>
          </div>
          <div className="form-actions">
            <button type="submit" className="btn is-quiet" disabled={!draft.role.trim()}>
              {draft.id ? "Save changes" : "Add this person"}
            </button>
            {people.length ? (
              <button type="button" className="link-btn" onClick={() => setDraft(null)}>
                Cancel
              </button>
            ) : null}
          </div>
        </form>
      ) : (
        <button type="button" className="add-btn" onClick={() => setDraft({ ...blank, kind: people.some((p) => p.kind === "subject") ? "witness" : "subject" })}>
          <Plus size={16} aria-hidden /> Add {people.length ? "another person" : "a person"}
        </button>
      )}
      <label className="check is-none" data-stage-thing="option:people:none">
        <input type="checkbox" checked={none} onChange={(e) => setPeopleNone(e.target.checked)} /> {people.length ? "No one else to add" : "No one else was involved, or I'd rather not say"}
      </label>
    </div>
  );
}
