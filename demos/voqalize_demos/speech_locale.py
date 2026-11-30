"""``speech_locale`` — the locale a Latin American demo's speech legs carry.

Since speech #268 every language a voice speaks is a locale (``ll-RR`` or
``ll-NNN``), and a bare tag resolves to the voice's own primary locale for it.
For Javier that is ``es`` → ``es-ES``: the Chilean demos, which sent a bare
``"es"``, spoke the Spanish of Spain on prod from that release (2026-11-30). So
Spanish goes out as ``es-419``, Latin American Spanish, on both legs. The
recognizer matches a tag by the part before the first hyphen, so it hears
``es-419`` as Spanish, exactly as it heard ``es``.

English is left bare on purpose: Javier's only English is ``en-ES``, Spanish-
accented English, which is the man the Chilean demos mean. A brain keeps its own
``"en"``/``"es"`` keys for its prompts, its toggle and its screen; only the
configure it sends goes through here.
"""

from __future__ import annotations

#: Latin American Spanish.
LATAM_SPANISH = "es-419"


def speech_locale(lang: str) -> str:
    """The tag both speech legs carry for a brain's language key ``lang``:
    ``es-419`` for ``"es"``, anything else unchanged."""
    return LATAM_SPANISH if lang == "es" else lang


__all__ = ["LATAM_SPANISH", "speech_locale"]
