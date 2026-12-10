"""``demos/manifest.json`` against the build that ships it.

The manifest is the list ``build.mjs`` builds and the marketing site reads for
the gallery. An entry marked ``"unlisted": true`` is built and served at
``/demos/<name>`` like every other demo, but no list shows it; the field is
``true`` or left out, so a reader can test it for truth.
"""

import json
import re
from pathlib import Path

DEMOS = Path(__file__).resolve().parents[1]
MANIFEST = json.loads((DEMOS / "manifest.json").read_text())["demos"]
CLOUDBUILD = (DEMOS / "cloudbuild.web.yaml").read_text()


def test_entries_have_the_card_fields_and_nothing_else():
    names = [d["name"] for d in MANIFEST]
    assert len(names) == len(set(names)), "a demo is listed twice"
    for d in MANIFEST:
        for key in ("name", "title", "tagline"):
            assert isinstance(d.get(key), str) and d[key], f"{d.get('name')!r} needs a {key}"
        assert set(d) <= {"name", "title", "tagline", "unlisted"}, f"{d['name']}: unknown fields"


def test_unlisted_is_true_or_absent():
    for d in MANIFEST:
        assert d.get("unlisted", True) is True, f'{d["name"]}: "unlisted" is true or left out'


def test_doom_is_unlisted():
    (doom,) = [d for d in MANIFEST if d["name"] == "doom"]
    assert doom["unlisted"] is True


def test_every_entry_has_a_frontend_to_build():
    """``build.mjs`` builds every entry, listed or not, from ``<name>/frontend``."""
    missing = [
        d["name"]
        for d in MANIFEST
        if not (DEMOS / d["name"] / "frontend" / "package.json").is_file()
    ]
    assert not missing, f"manifest entries with no frontend/package.json: {missing}"


def test_every_entry_gets_its_wiring_from_the_web_build():
    """Each demo's ``_<NAME>_AGENT`` / ``_<NAME>_PK`` is declared and passed to ``build.mjs``.

    Without both, the demo builds with empty wiring and its page says the
    publishable key is missing, in every environment, with a green build.
    """
    for d in MANIFEST:
        up = d["name"].upper()
        for part in ("AGENT", "PK"):
            assert re.search(rf"^  _{up}_{part}: ''$", CLOUDBUILD, re.M), (
                f"_{up}_{part} not declared"
            )
            assert f"'VITE_{up}_{part}=${{_{up}_{part}}}'" in CLOUDBUILD, (
                f"VITE_{up}_{part} not passed"
            )
