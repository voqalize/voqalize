import { MapPin, Search } from "lucide-react";
import { useId, useState } from "react";
import { type Unit, type UnitKind, searchUnits, unitByCode, unitKindLabel } from "../../data/company";
import type { Field } from "../graph";
import { type PlaceValue, useIntake } from "../store";

const KINDS: Record<string, UnitKind[] | undefined> = {
  store: ["store", "franchise", "ecom"],
  hr_unit: ["corporate", "factory", "warehouse", "store", "franchise", "ecom"],
};

/** A place: search the company's units by name, city, code or PIN, or give a city and a note when none fits. */
export function PlaceStep({ field }: { field: Field }) {
  const value = useIntake((s) => s.answers[field.id] as PlaceValue | undefined);
  const setAnswer = useIntake((s) => s.setAnswer);
  const [query, setQuery] = useState("");
  const [manual, setManual] = useState(false);
  const [active, setActive] = useState(0);
  const list = useId();
  const unit = unitByCode(value?.unit_code);
  const results = query.trim() ? searchUnits(query, KINDS[field.id], 8) : [];
  const pick = (u: Unit) => {
    setAnswer(field.id, { unit_code: u.code, city: u.city, state: u.state, pin: u.pin, ...(value?.note ? { note: value.note } : {}) });
    setQuery("");
  };
  const patch = (p: Partial<PlaceValue>) => {
    const next = { ...(value ?? {}), ...p };
    for (const k of Object.keys(next) as (keyof PlaceValue)[]) if (!next[k]) delete next[k];
    setAnswer(field.id, Object.keys(next).length ? next : null);
  };
  const chosen = unit || value?.city || value?.pin;
  return (
    <div className="place-step" data-field={field.id}>
      {chosen && !manual ? (
        <div className="place-chosen" data-stage-thing={`place:${field.id}`}>
          <MapPin size={18} aria-hidden />
          <div>
            <p className="place-name">{unit ? unit.name : value?.city}</p>
            <p className="place-meta">
              {unit ? `${unitKindLabel(unit.kind)}, ${unit.city}, ${unit.state} ${unit.pin}` : [value?.pin && `PIN ${value.pin}`].filter(Boolean).join("")}
              {unit ? <span className="code">{unit.code}</span> : null}
            </p>
          </div>
          <button type="button" className="link-btn" onClick={() => setAnswer(field.id, value?.note ? { note: value.note } : null)}>
            Change
          </button>
        </div>
      ) : manual ? (
        <div className="date-row">
          <label className="field">
            <span>City</span>
            <input type="text" autoComplete="off" value={value?.city ?? ""} onChange={(e) => patch({ city: e.target.value, unit_code: undefined })} />
          </label>
          <label className="field is-pin">
            <span>PIN code</span>
            <input type="text" inputMode="numeric" maxLength={6} value={value?.pin ?? ""} onChange={(e) => patch({ pin: e.target.value.replace(/\D/g, ""), unit_code: undefined })} />
          </label>
          <button type="button" className="link-btn" onClick={() => setManual(false)}>
            Search the list instead
          </button>
        </div>
      ) : (
        <div className="place-search">
          <div className="search-box">
            <Search size={16} aria-hidden />
            <input
              type="search"
              role="combobox"
              aria-expanded={results.length > 0}
              aria-controls={list}
              aria-autocomplete="list"
              aria-activedescendant={results[active] ? `${list}-${results[active]!.code}` : undefined}
              aria-labelledby={`h-${field.id}`}
              placeholder="Store, factory, office, city, code or PIN"
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setActive(0);
              }}
              onKeyDown={(e) => {
                if (e.key === "ArrowDown") setActive((a) => Math.min(results.length - 1, a + 1));
                else if (e.key === "ArrowUp") setActive((a) => Math.max(0, a - 1));
                else if (e.key === "Enter" && results[active]) {
                  e.preventDefault();
                  pick(results[active]!);
                } else return;
                e.preventDefault();
              }}
            />
          </div>
          {results.length ? (
            <ul className="place-results" role="listbox" id={list}>
              {results.map((u, i) => (
                <li key={u.code} id={`${list}-${u.code}`} role="option" aria-selected={i === active} className={i === active ? "is-active" : undefined} onMouseDown={(e) => e.preventDefault()} onClick={() => pick(u)}>
                  <span className="place-name">{u.name}</span>
                  <span className="place-meta">
                    {unitKindLabel(u.kind)}, {u.city} {u.pin}
                  </span>
                  <span className="code">{u.code}</span>
                </li>
              ))}
            </ul>
          ) : query.trim() ? (
            <p className="muted">Nothing on the list matches “{query.trim()}”.</p>
          ) : null}
          <button type="button" className="link-btn" onClick={() => setManual(true)}>
            It's not on the list: enter a city
          </button>
        </div>
      )}
      <label className="field is-wide">
        <span>Where exactly (optional)</span>
        <input type="text" value={value?.note ?? ""} placeholder="Cutting floor, line 4; the trial rooms…" onChange={(e) => patch({ note: e.target.value })} />
      </label>
    </div>
  );
}
