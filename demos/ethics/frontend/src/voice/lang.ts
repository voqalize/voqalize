/**
 * The visitor's language (EN / हिंदी, from persona.json), remembered across
 * reloads in localStorage so a reload mid-call keeps it and the next call (or
 * a redial) starts in it. Before a call a press only changes it, and the
 * connect `init` carries it; during one, a press sends the typed app event
 * `language_requested {language}` and the toggle follows the brain's
 * `language_changed {language}` site command.
 */
import { create } from "zustand";
import { PERSONA, type Language } from "../persona";

const KEY = "ethics-lang";
const codes = PERSONA.languages.map((l) => l.code);

function load(): Language["code"] {
  try {
    const v = localStorage.getItem(KEY);
    if (v && codes.includes(v as Language["code"])) return v as Language["code"];
  } catch {
    /* storage unavailable */
  }
  return PERSONA.default_language;
}

export const useLang = create<{ lang: Language["code"]; setLang(code: string): void }>((set) => ({
  lang: load(),
  setLang(code) {
    if (!codes.includes(code as Language["code"])) return;
    set({ lang: code as Language["code"] });
    try {
      localStorage.setItem(KEY, code);
    } catch {
      /* storage unavailable: kept for this page only */
    }
    document.documentElement.lang = code === "hi" ? "hi-IN" : "en-IN";
  },
}));

/** The live call's `client.sendUIEvent`, while a call is up. */
export const useLangLink = create<{ send: ((event: string, payload: unknown) => void) | null }>(() => ({ send: null }));

export function requestLanguage(code: string) {
  const { send } = useLangLink.getState();
  if (!send) {
    useLang.getState().setLang(code);
    return;
  }
  if (code === useLang.getState().lang) return;
  try {
    send("language_requested", { language: code });
  } catch (err) {
    console.warn("language_requested not sent", err);
  }
}

/** The brain's `language_changed`: the toggle follows (and is remembered). */
export function languageChanged(payload: unknown) {
  const code = (payload as { language?: string } | null)?.language;
  if (code) useLang.getState().setLang(code);
}
