"""Spanish goes out as Latin American Spanish, English stays bare.

A bare ``es`` resolves to the voice's own primary Spanish locale, which for
Javier is ``es-ES`` (speech #268). The demos that speak Spanish to Chile and
Latin America send ``es-419`` on both legs instead; their rows in
``test_demo_voice_contract.py`` and their e2e files check the frames on the wire.
"""

from __future__ import annotations

from voqalize_demos.speech_locale import LATAM_SPANISH, speech_locale


def test_spanish_is_latin_american() -> None:
    assert LATAM_SPANISH == "es-419"
    assert speech_locale("es") == "es-419"


def test_english_is_left_to_the_voice() -> None:
    # Javier's only English is en-ES, by design: no region is added.
    assert speech_locale("en") == "en"
