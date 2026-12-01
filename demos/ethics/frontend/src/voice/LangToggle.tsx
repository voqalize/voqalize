import { PERSONA } from "../persona";
import { requestLanguage, useLang } from "./lang";

/** EN / हिंदी, labels from persona.json. `tone` picks the light or dark surface it sits on. */
export function LangToggle({ tone = "dark" }: { tone?: "dark" | "light" }) {
  const lang = useLang((s) => s.lang);
  return (
    <div className={`lang is-${tone}`} role="group" aria-label="Language">
      {PERSONA.languages.map((l) => (
        <button
          key={l.code}
          type="button"
          lang={l.code}
          className={`lang-btn${lang === l.code ? " is-on" : ""}`}
          aria-pressed={lang === l.code}
          title={`Talk in ${l.label}`}
          onClick={() => requestLanguage(l.code)}
        >
          {l.toggle}
        </button>
      ))}
    </div>
  );
}
