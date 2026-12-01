/**
 * The helpline agent's character, read from `demos/ethics/persona.json`, the
 * one place it lives (the brain reads the same file). The avatar, the name on
 * the call buttons, alt text and the EN / हिंदी toggle all read it from here.
 * To change the character, edit persona.json and add
 * `src/characters/<avatar_character>.webp`; nothing in this app names her.
 */
import persona from "../../persona.json";

export interface Language {
  code: "en" | "hi";
  label: string;
  toggle: string;
}

/** The agent's job on a page: the helpline everywhere it is shown, the intake room on /speak-up. */
export type Job = "contact" | "speakup";

export interface Persona {
  id: string;
  display_name: string;
  role: string;
  roles: Record<Job, string>;
  avatar_character: string;
  voices: Record<string, string>;
  languages: Language[];
  default_language: Language["code"];
}

export const PERSONA = persona as unknown as Persona;

/** The job for an app path (under the base): the room on /speak-up, the helpline elsewhere. */
export function jobFor(path: string): Job {
  const p = `/${path.split("?")[0]!.replace(/^\/+|\/+$/g, "")}`;
  return p === "/speak-up" || p.startsWith("/speak-up/") ? "speakup" : "contact";
}

/** The label under the name for the page in front. */
export const roleFor = (path: string): string => PERSONA.roles?.[jobFor(path)] ?? PERSONA.role;
