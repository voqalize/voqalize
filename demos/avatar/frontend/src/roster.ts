/**
 * Who the visitor can talk to, and in what.
 *
 * Two live sources, joined by voice id, and nothing written down here but the
 * thirty names:
 *
 *   * the avatar runtime's own roster (`listCharacters`): each face's still,
 *     its gender and the voice that is its own;
 *   * the Voqalize catalog (`GET /api/v1/catalog.get`, same-origin through the
 *     site's `/api` rewrite): every voice's locales as the speech tier publishes
 *     them in `/voices.json`, with display names, and the languages the
 *     recognizer hears.
 *
 * A locale is offered when the voice speaks that exact locale and the
 * recognizer hears its language, so a locale added to a voice appears here
 * without a change to this page.
 */

import { type CharacterInfo, listCharacters } from "@voqalize/avatar";

/** The thirty characters this demo offers, by face name. */
export const CAST = [
  "aaliyah", "aditya", "amara", "ananya", "andrei", "arjun", "chiara", "daniel", "elodie", "emily",
  "freya", "jasmine", "javier", "jordan", "karthik", "kasia", "kavya", "lukas", "madison", "marcus",
  "meera", "nikhil", "oliver", "priya", "riya", "rohan", "ryan", "samuel", "sofia", "tyler",
] as const;

/** The face a call opens on when nothing else was picked; the brain agrees. */
export const DEFAULT_FACE = "emily";

export interface Locale {
  /** `es-MX`, `en-FR`. */
  tag: string;
  /** `es`. */
  language: string;
  /** `Spanish (Mexico)`, `English (French accent)`. */
  label: string;
  /** The voice's own first locale for this language. */
  primary: boolean;
}

export interface Character {
  /** What `createAvatar` takes, and what the brain is sent. */
  face: string;
  /** `Emily`. */
  name: string;
  gender: "female" | "male" | string;
  still: string;
  voice: string;
  /** Every locale this character can be talked to in, default first. */
  locales: Locale[];
}

interface CatalogLocale {
  locale: string;
  language: string;
  display_name?: string;
  primary?: boolean;
}

interface Catalog {
  voices: { id: string; locales?: CatalogLocale[]; default_locale?: string | null }[];
  languages: { code: string; stt?: boolean }[];
}

const titled = (name: string) => name.charAt(0).toUpperCase() + name.slice(1);

const englishNames = (() => {
  try {
    return new Intl.DisplayNames(["en"], { type: "language" });
  } catch {
    return null;
  }
})();

/** `hi` → `Hindi`. */
export function languageName(code: string): string {
  try {
    return englishNames?.of(code) ?? code;
  } catch {
    return code;
  }
}

async function fetchCatalog(): Promise<Catalog> {
  const res = await fetch("/api/v1/catalog.get", { headers: { Accept: "application/json" } });
  if (!res.ok) throw new Error(`catalog.get answered ${res.status}`);
  return (await res.json()) as Catalog;
}

/** The thirty, in a stable order (featured first, then by name), each with
 *  the locales it is offered in. A face the runtime does not carry, or whose
 *  voice serves no locale, is left out rather than shown broken. */
export async function loadRoster(): Promise<Character[]> {
  const [faces, catalog] = await Promise.all([listCharacters(), fetchCatalog()]);
  const heard = new Set(catalog.languages.filter((l) => l.stt).map((l) => l.code));
  const voices = new Map(catalog.voices.map((v) => [v.id, v]));
  const offered = new Set<string>(CAST);
  const out: Character[] = [];
  for (const info of faces as readonly CharacterInfo[]) {
    if (!offered.has(info.name)) continue;
    const voiceId = info.suggestedVoices[0];
    const voice = voiceId ? voices.get(voiceId) : undefined;
    if (!voice) continue;
    const locales = (voice.locales ?? [])
      .filter((l) => heard.has(l.language))
      .map((l) => ({
        tag: l.locale,
        language: l.language,
        label: l.display_name ?? l.locale,
        primary: Boolean(l.primary),
      }));
    if (!locales.length) continue;
    // The voice's default locale first: it is what the picker opens on.
    const first = locales.findIndex((l) => l.tag === voice.default_locale);
    if (first > 0) locales.unshift(...locales.splice(first, 1));
    out.push({
      face: info.name,
      name: titled(info.name),
      gender: info.gender,
      still: info.still,
      voice: voiceId,
      locales,
    });
  }
  const featured = ["emily", "javier", "aditya", "ananya", "kasia", "marcus"];
  const rank = (c: Character) => {
    const i = featured.indexOf(c.face);
    return i < 0 ? featured.length : i;
  };
  return out.sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}

/** The locale a character opens on: the one asked for if it speaks it, else
 *  its first locale in the asked language, else its default. */
export function pickLocale(character: Character, wanted?: string | null, language?: string | null): Locale {
  return (
    character.locales.find((l) => l.tag === wanted) ??
    character.locales.find((l) => l.language === language && l.primary) ??
    character.locales.find((l) => l.language === language) ??
    character.locales[0]
  );
}

/** A character's locales grouped by language, for the language menu. */
export function byLanguage(locales: readonly Locale[]): { language: string; name: string; locales: Locale[] }[] {
  const groups = new Map<string, Locale[]>();
  for (const l of locales) groups.set(l.language, [...(groups.get(l.language) ?? []), l]);
  return [...groups].map(([language, list]) => ({ language, name: languageName(language), locales: list }));
}
