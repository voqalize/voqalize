"""The character, read from ``../persona.json`` — the one place it lives.

The brain takes the display name for its prompt and written lines, the role
label per page, the voice for each language, the languages offered, the default
and the gender of the Hindi first-person forms from here; the page reads the
same file (``frontend/src/persona.ts``). To change the character (Rohan is the
owner's alternative), edit ``persona.json``. To add a language, add it there and
give it a row in every table of :mod:`.lines` (``brain.py`` asserts it).
"""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path

from voqalize.sdk.wire import Language, Voice

PATH = Path(__file__).resolve().parent.parent / "persona.json"


@dataclass(frozen=True)
class Persona:
    id: str
    name: str
    role: str
    roles: dict[str, str]
    avatar: str
    voices: dict[str, str]
    languages: tuple[str, ...]
    labels: dict[str, str]
    default_language: str
    #: The gender of the first-person forms the character uses in Hindi.
    hindi_forms: str = "feminine"

    def voice(self, tag: str) -> Voice | str:
        """The voice for ``tag``, as the catalog member when there is one."""
        voice_id = self.voices[tag]
        try:
            return Voice(voice_id)
        except ValueError:
            return voice_id

    def language(self, tag: str) -> Language | str:
        try:
            return Language(tag)
        except ValueError:
            return tag

    def tag(self, value: str | None) -> str:
        """A language tag the persona speaks, from a tag or a name; else the default."""
        v = (value or "").strip().lower()
        for tag in self.languages:
            if v in (tag, self.labels[tag].lower()):
                return tag
        return self.default_language


def load(path: Path = PATH) -> Persona:
    raw = json.loads(path.read_text(encoding="utf-8"))
    langs = tuple(str(x["code"]) for x in raw["languages"])
    persona = Persona(
        id=raw["id"],
        name=raw["display_name"],
        role=raw["role"],
        roles=dict(raw.get("roles") or {}),
        avatar=raw["avatar_character"],
        voices=dict(raw["voices"]),
        languages=langs,
        labels={str(x["code"]): str(x["label"]) for x in raw["languages"]},
        default_language=raw["default_language"],
        hindi_forms=str(raw.get("hindi_forms", "feminine")),
    )
    assert persona.default_language in langs, "persona.json: default_language is not offered"
    assert set(langs) <= set(persona.voices), "persona.json: a language has no voice"
    return persona


PERSONA = load()
