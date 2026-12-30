"""Writes the tables package kit is tested against, by running the Python helpers.

    cd demos && uv run --frozen --python 3.12 python \
        ../go/brainkit/kit/testdata/gen/gen.py [--out DIR]

It writes ``testdata/*.json`` and ``pytables.go`` (the Unicode sets Python's ``re``
and ``repr`` go by). Python 3.12 (Unicode 15.0.0) is what the demos' image runs,
and another version would write other tables, so any other is refused. Every random
choice is from a fixed seed: running it again leaves no diff
(``KIT_REGEN=1 go test -run TestTablesAreCurrent ./kit`` checks that).

Values are written tagged, because JSON has fewer types than Python: ``null``,
``true``/``false``, ``["i", digits]``, ``["f", float.hex()]``, ``["s", text]``,
``["x", hex of the UTF-8 with surrogates let through]``, ``["l", ...]`` a list,
``["t", ...]`` a tuple, ``["d", [key, value], ...]`` a dict.
"""

# ruff: noqa: RUF001 - the look-alike characters are the point of the random material

from __future__ import annotations

import argparse
import asyncio
import hashlib
import json
import math
import random
import re
import struct
import sys
import unicodedata
from collections.abc import AsyncGenerator, Callable
from pathlib import Path
from typing import Any, cast

if sys.version_info[:2] != (3, 12) or unicodedata.unidata_version != "15.0.0":
    sys.exit(f"needs Python 3.12 with Unicode 15.0.0, this is {sys.version}")

from loguru import logger
from voqalize_demos import (
    PATIENCE,
    PHRASES,
    FallbackLine,
    ScreenState,
    hello_for,
    landed,
    screen_prose,
    silent_turn,
)
from voqalize_demos import language_hold as hold
from voqalize_demos.discovery import discover
from voqalize_demos.speech_locale import LATAM_SPANISH, speech_locale

from voqalize.sdk import Speech, SpeechChunk, SpeechEnd, SpeechStart
from voqalize.sdk.wire import AckConfig, Config, IdleConfig, SttConfig, TtsConfig

discover()

from voqalize_demos._loaded.cannonhome.brain import (  # noqa: E402
    language_of as cannonhome_language_of,
)
from voqalize_demos._loaded.clini.brain import language_of as clini_language_of  # noqa: E402
from voqalize_demos._loaded.ethics.spoken import inr as ethics_inr  # noqa: E402
from voqalize_demos._loaded.explora.brain import language_of as explora_language_of  # noqa: E402
from voqalize_demos._loaded.holidays.engine import money as holidays_money  # noqa: E402
from voqalize_demos._loaded.payroll_site.data import inr as payroll_inr  # noqa: E402
from voqalize_demos._loaded.payroll_site.rejoin import Rejoin  # noqa: E402
from voqalize_demos._loaded.shopping.catalog import CATALOG, summary  # noqa: E402
from voqalize_demos._loaded.support.catalog import ORDERS, order_detail  # noqa: E402

KIT = Path(__file__).resolve().parents[2]
ALL = "".join(map(chr, range(0x110000)))
BLOCK = 0x1000


def tag(v: Any) -> Any:
    if v is None or v is True or v is False:
        return v
    if isinstance(v, int):
        return ["i", str(v)]
    if isinstance(v, float):
        return ["f", v.hex()]
    if isinstance(v, str):
        try:
            v.encode()
        except UnicodeEncodeError:
            return ["x", v.encode("utf-8", "surrogatepass").hex()]
        return ["s", v]
    if isinstance(v, list):
        return ["l", *map(tag, v)]
    if isinstance(v, tuple):
        return ["t", *map(tag, v)]
    if isinstance(v, dict):
        return ["d", *([tag(k), tag(x)] for k, x in v.items())]
    raise TypeError(type(v))


def blocks(answer: Callable[[str], str]) -> list[str]:
    """A digest of ``answer(ch)`` over every code point, per 4,096 of them."""
    out: list[str] = []
    for at in range(0, len(ALL), BLOCK):
        joined = "\n".join(answer(ch) for ch in ALL[at : at + BLOCK])
        out.append(hashlib.sha256(joined.encode("utf-8", "surrogatepass")).hexdigest()[:16])
    return out


# ─── Random material ──────────────────────────────────────────────────────────

POOLS = [
    "abcdefghijklmnopqrstuvwxyz ABCXYZ 0123456789 _-.,:;!?",
    "'\"\\/\t\n\r{}[]()",
    "áéíóúñü¿¡ÁÉÍÑçßøåı İſK",
    "यह रहा। नमस्ते हो गया ఇదిగో வணக்கம் ಆಯ್ತು ନ বাংলা",
    "日本語中文한국어 العربية עברית",
    "\x00\x01\x07\x08\x0b\x0c\x1b\x1c\x1f\x7f\x80\x85\x9f\xa0\xad\u200b\u200d\u2028\u2029\u202f\u3000\ufeff\ufffd\ufffe",
    "🙂👩‍💻🇮🇳𝔘\U0002f800\U000e0001\U000f0000\U0010ffff\U0001fae8",
    "₹–—“”‘’…•½²Ⅷ٣०",
]
SURROGATES = "\ud800\udbff\udc00\udfff"


def text(r: random.Random, longest: int = 12, *, lone: bool = True) -> str:
    n = r.choice([0, 1, 2, 3, r.randrange(longest + 1)])
    kind = r.random()
    if kind < 0.35:
        return "".join(r.choice(POOLS[0]) for _ in range(n))
    if kind < 0.6:
        return "".join(r.choice(POOLS[r.randrange(2)]) for _ in range(n))
    if kind < 0.9:
        return "".join(r.choice(r.choice(POOLS)) for _ in range(n))
    if lone and kind < 0.93:
        return "".join(r.choice(SURROGATES + "a'") for _ in range(n))
    return "".join(
        chr(c) for c in (r.randrange(0x110000) for _ in range(n)) if not 0xD800 <= c < 0xE000
    )


def number(r: random.Random) -> int | float:
    match r.randrange(8):
        case 0:
            return r.randrange(-10, 100)
        case 1:
            return r.choice([1, -1]) * r.getrandbits(r.choice([31, 32, 53, 63, 64, 65, 200]))
        case 2:
            return round(r.uniform(-1000, 1000), r.randrange(4))
        case 3:
            return float(r.randrange(-1000, 1000))
        case 4:
            return r.uniform(1, 10) * 10.0 ** r.randrange(-8, 20)
        case 5:
            return 10.0 ** r.randrange(-320, 309)
        case 6:
            return cast(float, struct.unpack("<d", r.randbytes(8))[0])
        case _:
            return r.choice([0, 0.0, -0.0, math.inf, -math.inf, math.nan, 5e-324, 1e16, 1e-4])


def value(r: random.Random, depth: int = 0) -> Any:
    kind = r.random()
    if depth < 4 and kind < (0.55 if depth == 0 else 0.3):
        n = r.choice([0, 1, 1, 2, 3, r.randrange(6)])
        match r.randrange(4):
            case 0:
                return [value(r, depth + 1) for _ in range(n)]
            case 1:
                return tuple(value(r, depth + 1) for _ in range(n))
            case _:
                return {key(r): value(r, depth + 1) for _ in range(n)}
    if kind < 0.75:
        return text(r)
    if kind < 0.92:
        return number(r)
    return r.choice([None, True, False])


def key(r: random.Random) -> Any:
    if r.random() < 0.85:
        return text(r, 8)
    return r.choice([r.randrange(10**6), None, (1, "a"), r.uniform(0, 1), -3, ()])


# ─── The tables ───────────────────────────────────────────────────────────────


def constants() -> dict[str, Any]:
    return {
        "patience": PATIENCE,
        "latam_spanish": LATAM_SPANISH,
        "english_sentences": hold.ENGLISH_SENTENCES,
        "held_note": hold.HELD_NOTE,
        "phrases": {str(lang): dict(row) for lang, row in PHRASES.items()},
    }


def hellos() -> dict[str, Any]:
    names = list(silent_turn_names())
    odd = [
        "",
        " ",
        "english",
        "klingon",
        "hindi!",
        "hin di",
        "h\u0130nd\u0130",
        "h\u0131ndi",
        "\u212aannada",
        "\u212aANNADA",
        "\uff28indi",
        "Hindi\x00",
        "\u200bhindi",
        "hindi\ufeff",
    ]
    pads = ["", " ", "\t\n", "\x1c", "\x1f", "\x85", "\xa0", "\u2003", "\u3000", "\u2028", "\u180e"]
    rows = [*odd]
    for n in names:
        for form in (n, n.upper(), n.title(), n.swapcase(), n[:-1]):
            rows += [pad + form + pad for pad in pads]
    lowers = {f"{ord(c):x}": c.lower() for c in ALL if c.lower() != c and c.lower().isascii()}
    return {"cases": [[n, hello_for(n)] for n in rows], "lowers_to_ascii": lowers}


def silent_turn_names() -> list[str]:
    from voqalize_demos import greeting

    return list(greeting._HELLO_BY_LANGUAGE)  # pyright: ignore[reportPrivateUsage]


def locales() -> list[Any]:
    langs = ["es", "en", "", "ES", "Es", "es-ES", "es-419", "es ", "hi", "es-CL", "pt", "ta"]
    return [[lang, speech_locale(lang)] for lang in langs]


def reprs() -> dict[str, Any]:
    r = random.Random(20261229)
    real: list[Any] = [
        {"count": len(CATALOG), "results": [summary(p) for p in CATALOG]},
        {"products": list(CATALOG)},
        *({"product": p} for p in CATALOG),
        {"orders": [order_detail(o) for o in ORDERS]},
        {"error": "unknown product 'x'"},
        {"status": "highlighted", "item": None},
        {"status": "recorded", "passed": True},
        {"status": "filled", "fields": sorted({"owner": 1, "pet": 2})},
        {"day": "Tuesday — today", "free_times": "fully booked — offer the next day"},
        {"on screen now": {"city": "NOT CHOSEN"}, "next": "पता", "NOT DONE": ["it's", 'say "x"']},
    ]
    edge: list[Any] = [
        None, True, False, 0, -0, 1, -1, 2**31, 2**63 - 1, 2**63, -(2**63), 2**64, 10**40, -(10**40),
        0.0, -0.0, 1.0, -1.0, 0.1, 0.1 + 0.2, 1e15, 1e16, 123456789012345680.0, 9999999999999998.0,
        1e17, 1.5e16, 1e22, 1e23, 1e100, 1e-4, 1e-5, 0.00012345, 1.5e-7, 5e-324, 2.2250738585072014e-308,
        1.7976931348623157e308, math.inf, -math.inf, math.nan, 4.6, 100.0, 3.14159,
        "", "'", '"', "'\"", "it's", 'say "hi"', "it's \"x\"", "\\", "\\'", "a\nb", "\t\r\n", "\x00",
        "\x7f", "\x80", "\xa0", "\xad", "\u200b", "\u200d", "\u2028", "\u3000", "\ufeff", "\ue000",
        "\ud800", "\udfff'", "a\udc80", "\ud83d\ude42", "\U0001f642", "\U000e0100", "\U0010ffff",
        "\u0378", "\u2ebf0", "\U0002ebf0", "\U0001fae8", "é", "e\u0301", "नमस्ते", "\u0301",
        [], (), {}, [[]], ((),), [()], {"": {}}, (1,), ("a",), (None,), ([1],), (1, 2), [(1,), [2]],
        {1: "a", "1": "b"}, {None: None, True: False}, {(1, 2): [3]}, {1.5: 1, -2: ()},
        {"b": 1, "a": 2, "c": {"z": 1, "y": (2,)}}, "a'b\\c", "'\n", '"\'\t"', "\ud800\udc00", "\x1b[0m", 1e-323,
        4503599627370496.5, 0.3, 2.5e-5, 99999.99, [0.1, [None, (True,)]], {"": ""}, {"'": '"'},
    ]  # fmt: skip
    fuzz = [value(r) for _ in range(6000)]
    return {
        "real": [[tag(v), repr(v)] for v in real],
        "edge": [[tag(v), repr(v), tag(str(v))] for v in edge],
        "fuzz": [[tag(v), repr(v)] for v in fuzz],
        "code_points": blocks(lambda ch: repr(ch)),
    }


def screens() -> dict[str, Any]:
    r = random.Random(41)
    prose: list[Any] = []

    def add(where: dict[str, Any], actor: str | None) -> None:
        out = screen_prose(where) if actor is None else screen_prose(where, actor=actor)
        prose.append([tag(where), actor or "", tag(out)])

    for falsy in (None, "", 0, 0.0, -0.0, False, [], (), {}):
        add({"screen": falsy, "a_b": falsy}, None)
    for truthy in ("order_list", 3, 2.0, math.nan, True, ["a_b"], ("a_b",), {"a_b": 1}, " "):
        add({"x": 1, "screen": truthy, "deep_key": [truthy, {"in_ner": truthy}]}, "sales agent")
    add({}, None)
    add({"screen_context": None, "saved_drafts": "none", "Screen": "x"}, "travel agent")
    add({"screen": "orders", "orders": [order_detail(o) for o in ORDERS]}, "advisor")
    add({"screen": "home", "phones": list(CATALOG)}, None)
    add(
        {
            "n": {1: "a", None: ["b", (1, "it's")], (1, "a_b"): {}},
            "t": (1,),
            "e": [],
            "f": [[], [1]],
        },
        None,
    )
    for _ in range(1500):
        where = {key(r): value(r) for _ in range(r.randrange(5))}
        if r.random() < 0.7:
            where["screen"] = r.choice([text(r), value(r), "check_in", "home"])
        add(where, r.choice([None, "travel agent", "patient", "व्यक्ति"]))

    states: list[Any] = []
    for _ in range(200):
        actor = r.choice([None, "sales agent", "patient"])
        read_tool = r.choice(["get_screen_context", "read_screen"])
        state = (
            ScreenState(read_tool=read_tool)
            if actor is None
            else ScreenState(read_tool=read_tool, actor=actor)
        )
        steps: list[Any] = []
        for _ in range(r.randrange(1, 10)):
            what = text(r, lone=False)
            match r.choice(["moved", "happened", "read", "stale"]):
                case "moved":
                    steps.append(["moved", what, state.moved(what), state.version])
                case "happened":
                    steps.append(["happened", what, state.happened(what), state.version])
                case "read":
                    state.read()
                    steps.append(["read", "", "", state.version])
                case _:
                    steps.append(["stale", "", state.stale() or "", state.version])
        states.append([read_tool, actor or "", steps])
    return {"prose": prose, "states": states}


# ─── Dict keys ────────────────────────────────────────────────────────────────


def any_key(r: random.Random) -> Any:
    """A key from a small pool, so that equal ones in other spellings meet. A NaN is a
    new object each time: Python finds the same object again, which Go cannot say."""
    pool = [
        True, 1, 1.0, False, 0, 0.0, -0.0, None, 2, 2.0, 1.5, -1, -1.0,
        2**53, 2.0**53, 2**53 + 1, 2**63, 2.0**63, 2**64, 2.0**64, 10**400, 1e300, int(1e300),
        math.inf, -math.inf, float("nan"), 0.1, 5e-324,
        "", "1", "a", "A", "None", "True", "é", "e\u0301", "\ud800", "\udcff", "\ud83d\ude42", "\U0001f642",
    ]  # fmt: skip
    if r.random() < 0.75:
        return r.choice(pool)
    return tuple(r.choice([any_key(r), r.choice(pool)]) for _ in range(r.randrange(3)))


def dicts() -> list[Any]:
    r = random.Random(1001)
    unhashable: list[Any] = [[], [1], {}, {"a": 1}, ([],), (1, ({},))]
    out: list[Any] = []
    for _ in range(1500):
        d: dict[Any, Any] = {}
        steps: list[Any] = []
        for n in range(r.randrange(1, 16)):
            k = r.choice(unhashable) if r.random() < 0.02 else any_key(r)
            try:
                if r.random() < 0.65:
                    d[k] = n
                    steps.append(["set", tag(k), n])
                else:
                    steps.append(["get", tag(k), d.get(k, -1)])
            except TypeError:
                steps.append(["refused", tag(k), 0])
        out.append([steps, repr(d)])
    return out


# ─── Language hold ────────────────────────────────────────────────────────────

ENGLISH = """Can you show me the sheets?|I want to see the price.|Yes, I hear you clearly.|
How much is shipping?|And lower net here.|No, it is.|See what for.|Okay.|I would like to know more, please.|
Do you have this in blue?|What are the opening hours!|Let's continue in English.|Recording in progress.|
Well, it's fine|That is what I want...|This is my first time here""".replace("\n", "").split("|")
SPANISH = """Hola, quiero ver las sábanas.|¿Puedes hablar en inglés?|Sí.|Lo Barnechea.|
¿Cuánto cuesta el examen?|Gracias, muy bien.|No, eso no.|Quiero una hora para mañana.|En ingles por favor.|
¿Habla INGLÉS?|Está bien!|Quisiera agendar""".replace("\n", "").split("|")
ODD = ["english", "ENGLISH", "engli\u017fh", "\u0130ngl\u00e9s", "\u0131ngles", "ingle\u0301s", "ingle\u017f",
       "\u00e9nglish", "anglais", "Englishman", "_english_", "english2", "\u0301english", "english\u0301",
       "english-speaking", "¿ingl\u00c9s?", "x\u00b2y", "one 2 three", "a1b c2d e3f", "It's a dog.", "i.e. this",
       "e.g.", "...", "?!", "नमस्ते आप कैसे हैं.", "½ cup of sugar.", "Ⅷ is the one.", "٣ de ٤", "日本語 です. か", "naïve café is it?"]  # fmt: skip
GAPS = [
    " ",
    " ",
    " ",
    "",
    "  ",
    "\n",
    "\t",
    "\xa0",
    "\u2003",
    "\u200b",
    "\x1c",
    "\x85",
    "\u3000",
    " . ",
    "? ",
]


def hold_texts() -> list[str]:
    r = random.Random(419)
    texts = ["", " ", ".", ". ", " .", "a. ", "a.b", "a.\n\nb", "Yes. No? Why!"]
    texts += [*ENGLISH, *SPANISH, *ODD]
    texts += [a + " " + b for a in ENGLISH for b in ENGLISH[:6]]
    while len(texts) < 2600:
        parts: list[str] = []
        lean = r.choice([ENGLISH, ENGLISH, SPANISH, ODD])
        for _ in range(r.randrange(1, 5)):
            s = r.choice(lean if r.random() < 0.7 else ENGLISH + SPANISH + ODD)
            if r.random() < 0.15:
                s = r.choice(
                    [s.upper(), s.lower(), s.rstrip(".?!"), s + "?", s[: r.randrange(len(s) + 1)]]
                )
            if r.random() < 0.1:
                s += text(r, lone=False)
            parts.append(s + r.choice(GAPS))
        texts.append("".join(parts))
    return texts


def pick_any(text: str, *, sure: bool = True) -> Any:
    """No language's rule: an answer from the text's digest, so that every mix of
    answers a demo's own ``language_of`` could give comes up."""
    n = hashlib.sha256(f"{sure}{text}".encode()).digest()[0]
    return ["en", "en", "en", "es", None, "pt"][n % 6]


def holds() -> dict[str, Any]:
    detectors = [clini_language_of, cannonhome_language_of, explora_language_of]
    cases: list[Any] = []
    for i, t in enumerate(hold_texts()):
        real = detectors[i % 3] if i % 5 else pick_any
        asked: dict[tuple[str, bool], str | None] = {}
        full: list[str] = []

        def of(text: str, *, sure: bool = True, real: Any = real, asked: Any = asked) -> Any:
            asked[text, sure] = got = real(text, sure=sure)
            return got

        def counted(text: str, *, sure: bool = True, of: Any = of, full: Any = full) -> Any:
            assert not sure
            full.append(text)
            return of(text, sure=sure)

        cases.append(
            {
                "text": t,
                "asks": hold.asks_for_english(t),
                "sentences": hold.english_sentences(t, counted),
                # What the count asked the detector, in order: the full sentences.
                "full": full,
                "plainly": hold.plainly_english(t, of),
                "heard": {s: hold.heard_language(t, s, of) or "" for s in ("es", "en", "")},
                "holds": {s: hold.holds_spanish(t, s, of) for s in ("es", "en", "")},
                "may": {s: hold.may_write_english(t, s, of) for s in ("es", "en", "")},
                "asked": [[s, sure, got or ""] for (s, sure), got in asked.items()],
            }
        )

    def every(pattern: str, at: str) -> list[str]:
        return blocks(lambda ch: str(int(hold.asks_for_english(pattern.replace(at, ch)))))

    def sentence_count(shape: str) -> list[str]:
        said = lambda _t, *, sure=True: "en"  # noqa: E731
        return blocks(
            lambda ch: str(hold.english_sentences(shape.replace("#", ch), cast(Any, said)))
        )

    return {
        "cases": cases,
        # Every code point, in place of each letter and on either side of the word.
        "asks_code_points": {
            p: every(p, "#")
            for p in (
                *("#english", "english#", "#ingles", "inglés#"),
                *("english"[:i] + "#" + "english"[i + 1 :] for i in range(7)),
                *("ingles"[:i] + "#" + "ingles"[i + 1 :] for i in range(6)),
            )
        },
        # Every code point as a letter, inside a word, as the end of a sentence, and as
        # the space after one.
        "sentence_code_points": {
            s: sentence_count(s) for s in ("a b #", "a b#c", "a b c# d e f", "a b c.#d e f")
        },
    }


# ─── The fallback line ────────────────────────────────────────────────────────


class _Brain:
    def __init__(self) -> None:
        self.asked: list[str] = []

    async def say_line(self, line: str, *, remember: bool = False) -> AsyncGenerator[Speech, None]:
        assert not remember
        self.asked.append(line)
        yield SpeechStart()
        yield SpeechChunk(line)
        yield SpeechEnd()


async def _model(steps: list[Any]) -> AsyncGenerator[Speech, None]:
    for kind, *lines in steps:
        if kind == "land":
            landed(*lines)
        else:
            yield SpeechStart()
            yield SpeechChunk(lines[0])
            yield SpeechEnd()


async def _fallbacks() -> list[Any]:
    r = random.Random(7)
    lines = ["It's open.", "Here it is.", "Done.", "हो गया।", ""]
    out: list[Any] = []

    def steps() -> list[Any]:
        made: list[Any] = []
        for _ in range(r.choice([0, 1, 1, 2, 3])):
            if r.random() < 0.8:
                made.append(["land", *(r.choice(lines) for _ in range(r.randrange(4)))])
            else:
                made.append(["say", r.choice(lines)])
        return made

    for _ in range(400):
        fallback, brain = FallbackLine(), _Brain()
        turns: list[Any] = []
        for _ in range(r.randrange(1, 7)):
            turn = steps()
            again = steps() if r.random() < 0.3 else None
            before = len(brain.asked)
            follow = None if again is None else (lambda a=again: _model(a))
            spoken = fallback.speak_if_silent(cast(Any, brain), _model(turn), follow)
            said = [e.text for e in [e async for e in spoken] if isinstance(e, SpeechChunk)]
            turns.append(
                {"turn": turn, "again": again, "heard": said, "line": brain.asked[before:]}
            )
        out.append(turns)
    return out


def fallbacks() -> list[Any]:
    # As BRAINKIT_DETERMINISTIC=1 does in Go.
    silent_turn.random.choice = lambda items: items[0]  # type: ignore[assignment]
    return asyncio.run(_fallbacks())


# ─── A configuration Python refuses to build ──────────────────────────────────


def configs() -> list[Any]:
    rows: list[Any] = []
    for tts, stt in [
        ({"language": "es"}, None), (None, {"language": "es"}), (None, {"languages": ["es", "en"]}),
        ({"language": "es"}, {"patience": 3}), ({"voice": "v"}, {"language": "es"}),
        ({"language": "es"}, {"language": "es"}), ({"language": "en", "voice": "v"}, {"language": "es"}),
        ({"voice": "v"}, None), (None, {"patience": 3}), (None, {"patience": 11}), (None, {"patience": -1}),
        ({"language": ""}, {"language": "es"}), ({"voice": " "}, None), (None, None),
    ]:  # fmt: skip
        try:
            Config(
                tts=None if tts is None else TtsConfig(**tts),
                stt=None if stt is None else SttConfig(**cast(Any, stt)),
                idle=IdleConfig(timeout_ms=1000),
                ack=AckConfig(enabled=False),
            )
            error = ""
        except ValueError as e:
            error = str(e)
        rows.append({"tts": tts, "stt": stt, "error": error})
    return rows


# ─── JSON, truth and strip ────────────────────────────────────────────────────


def jsons() -> list[Any]:
    """``[text, repr of what json.loads makes of it, its truth]``; ``null`` for a text it
    refuses."""
    r = random.Random(20)

    def plain(depth: int = 0) -> Any:
        kind = r.randrange(9 if depth < 3 else 6)
        if kind == 0:
            return r.choice([None, True, False])
        if kind <= 2:
            n = number(r)
            return n if isinstance(n, int) or math.isfinite(n) else 0.0
        if kind <= 5:
            return text(r, lone=False)
        if kind == 6:
            return [plain(depth + 1) for _ in range(r.randrange(4))]
        return {text(r, 6, lone=False): plain(depth + 1) for _ in range(r.randrange(5))}

    texts = [
        json.dumps(plain(), ensure_ascii=r.random() < 0.5, indent=r.choice([None, 1]))
        for _ in range(300)
    ]
    texts += ["-0", "-0.0", "1.0", "1e2", "1E400", "0.1e-7", "[]", "{}", '""', "0", " 1 "]
    texts += [
        '{"b": 1, "a": 2, "b": 3}',
        '{"a": {"z": 1, "y": [1, 1.0]}}',
        '"\\u00e9\\ud83d\\ude42"',
    ]
    texts += ["", "{", "[1,]", '{"a"}', "1 2", "{} {}", "nul", "'a'", "01", '{"a": 1,}', "[1 2]"]
    rows: list[Any] = []
    for t in texts:
        try:
            v = json.loads(t)
        except ValueError:
            rows.append([t, None, None])
        else:
            rows.append([t, repr(v), bool(v)])
    return rows


def strips() -> dict[str, Any]:
    r = random.Random(21)
    texts = [text(r, lone=False) for _ in range(200)]
    ends = ["", " ", "\t\n", "\x1c", "\x1f ", "\x85", "\xa0", "\u200b", "\u3000", "\ufeff"]
    texts += [a + "x y" + b for a in ends for b in ends]
    return {
        "texts": [[t, t.strip()] for t in texts],
        "blocks": blocks(lambda ch: "" if "\ud800" <= ch <= "\udfff" else f"{ch}x{ch}".strip()),
    }


# ─── Lower, casefold and split ────────────────────────────────────────────────


def lowers() -> dict[str, Any]:
    r = random.Random(24)
    # Few enough letters that a sigma meets every kind of neighbour: cased, not cased,
    # and those the rule for a final sigma looks past (a dot, an apostrophe, an accent).
    pool = "ΣΣΣσςΑαAaǅʰªß1 .'’:-\u0301\u00ad\u200d\u0345İıſKẞŉΐﬃꭰᏸ𐐀日\x1c\x1f\x85\u200b\n"
    texts = ["".join(r.choice(pool) for _ in range(r.randrange(1, 9))) for _ in range(1500)]
    texts += [text(r, lone=False) for _ in range(300)]
    texts += ["ΟΔΥΣΣΕΥΣ", "ΟΔΟΣ ΟΔΟΣ.", "Σ", "ΑΣ", "ΑΣ'Σ", "İSTANBUL", "STRASSE straße", ""]
    return {
        "texts": [[t, t.lower(), t.casefold(), t.split()] for t in texts],
        "lower": blocks(str.lower),
        # Each code point as a final sigma's neighbour: alone and behind a letter, on
        # either side.
        "sigma": blocks(lambda c: "|".join([f"{c}Σ", f"A{c}Σ", f"AΣ{c}", f"AΣ{c}A"]).lower()),
        "casefold": blocks(str.casefold),
        "split": blocks(lambda c: "|".join(f"{c}x{c}{c}y".split())),
    }


# ─── Rejoin ───────────────────────────────────────────────────────────────────


def rejoins() -> list[Any]:
    """Runs of ``[seconds since the last, what, session, brain, what take gave]``."""
    r = random.Random(22)
    runs: list[Any] = []
    for run in range(160):
        # Some with one call and one brain, whose socket is said to drop twice.
        sessions, serving = ("a", 1) if run % 4 == 0 else ("ab", 4)
        now = [0.0]
        calls: Rejoin[Any] = Rejoin(clock=lambda now=now: now[0])
        # An object each, as the brains are: Python tells them apart with `is`.
        brains = [[i] for i in range(4)]
        steps: list[Any] = []
        for _ in range(r.randrange(4, 25)):
            wait = r.choice([0, 0, 1, 60, 119, 120, 121, 3600, 43199, 43200, 43201])
            now[0] += wait
            what, sid, i = (
                r.choice(["hold", "take", "dropped"]),
                r.choice(sessions),
                r.randrange(serving),
            )
            gave = None
            if what == "take":
                took = calls.take(sid)
                gave = None if took is None else took[0]
            else:
                getattr(calls, what)(sid, brains[i])
            steps.append([wait, what, sid, i, gave])
        runs.append(steps)
    return runs


# ─── Rupees ───────────────────────────────────────────────────────────────────


def rupees() -> list[Any]:
    """What every demo that has this helper writes, which must be one thing."""
    r = random.Random(23)
    ns: list[int | float] = [0, -0.3, 0.5, 1.5, 2.5, -2.5, 999, 999.5, 1000, 99999, 100000, -125999]
    ns += [r.randrange(-(10 ** r.randrange(1, 13)), 10 ** r.randrange(1, 13)) for _ in range(200)]
    ns += [r.randrange(10**7) + r.choice([0.5, 0.49, 0.51]) for _ in range(100)]
    rows: list[Any] = []
    for n in ns:
        said = {inr(n) for inr in (payroll_inr, ethics_inr, holidays_money)}
        assert len(said) == 1, (n, said)
        rows.append({"n": tag(n), "said": said.pop()})
    return rows


# ─── pytables.go ──────────────────────────────────────────────────────────────


def shifts(become: dict[int, int]) -> list[tuple[int, int, int, int]]:
    """``(first, last, step, add)``: every step-th code point becomes itself plus add."""
    rows: list[tuple[int, int, int, int]] = []
    for c, to in sorted(become.items()):
        if rows:
            first, last, step, add = rows[-1]
            gap = c - last
            if add == to - c and gap <= 2 and (first == last or gap == step):
                rows[-1] = (first, c, gap, add)
                continue
        rows.append((c, c, 1, to - c))
    return rows


def runs_of(found: Callable[[str], bool]) -> list[tuple[int, int]]:
    rows: list[tuple[int, int]] = []
    for c, ch in enumerate(ALL):
        if found(ch):
            if rows and rows[-1][1] == c - 1:
                rows[-1] = (rows[-1][0], c)
            else:
                rows.append((c, c))
    return rows


def final(s: str) -> bool:
    """Whether the capital sigma that ends s is lowered to a final one."""
    return s.lower().endswith("ς")


def go_tables() -> str:
    def ranges(found: Any) -> list[tuple[int, int]]:
        return [(m.start(), m.end() - 1) for m in found]

    unprintable = runs_of(lambda ch: not ch.isprintable())
    # Python has no name for these two. A sigma is final behind a cased character, and an
    # ignorable one between them changes nothing.
    cased = runs_of(lambda ch: final(f"{ch}Σ"))
    ignorable = runs_of(lambda ch: not final(f"{ch}Σ") and final(f"A{ch}Σ"))
    tables = [
        ("unprintable", "what str.isprintable() is false for, which repr() escapes", unprintable),
        ("wordChars", r"what \w matches in a str pattern", ranges(re.finditer(r"\w+", ALL))),
        ("letters", r"what [^\W\d_] matches", ranges(re.finditer(r"[^\W\d_]+", ALL))),
        (
            "spaces",
            r"what \s matches, and what str.strip() removes",
            ranges(re.finditer(r"\s+", ALL)),
        ),
        ("cased", "what makes a capital sigma after it a final one in str.lower()", cased),
        ("caseIgnorable", "what str.lower() looks past beside a capital sigma", ignorable),
    ]
    out = [
        "// Code generated by testdata/gen/gen.py from Python 3.12 (Unicode 15.0.0). DO NOT EDIT.",
        "",
        "package kit",
    ]
    for name, says, rows in tables:
        out += [
            "",
            f"// {name} is {says}: inclusive ranges, in order.",
            f"var {name} = [][2]rune{{",
        ]
        for at in range(0, len(rows), 6):
            out.append("\t" + " ".join(f"{{0x{a:x}, 0x{b:x}}}," for a, b in rows[at : at + 6]))
        out.append("}")
    for name, method, change in (
        ("lowered", "lower", str.lower),
        ("folded", "casefold", str.casefold),
    ):
        changed = {ch: change(ch) for ch in ALL if change(ch) != ch}
        single = shifts({ord(ch): ord(to) for ch, to in changed.items() if len(to) == 1})
        out += [
            "",
            f"// {name} is what str.{method}() turns into one other character, in order.",
            f"var {name} = []shift{{",
        ]
        for at in range(0, len(single), 5):
            row = (
                f"{{0x{a:x}, 0x{b:x}, {step}, {add}}}," for a, b, step, add in single[at : at + 5]
            )
            out.append("\t" + " ".join(row))
        out += [
            "}",
            "",
            f"// {name}Long is what str.{method}() turns into more than one character.",
            f"var {name}Long = map[rune]string{{",
        ]
        long = [(ch, to) for ch, to in changed.items() if len(to) > 1]
        for ch, to in long:
            key = f"0x{ord(ch):x}:"
            escaped = "".join(f"\\u{ord(c):04x}" for c in to)
            pad = " " * (max(len(f"{ord(c):x}") for c, _ in long) - len(f"{ord(ch):x}"))
            out.append(f'\t{key}{pad} "{escaped}",')
        out.append("}")
    return "\n".join(out) + "\n"


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, default=KIT, help="the kit directory to write into")
    out: Path = parser.parse_args().out
    logger.remove()  # what the helpers log is not in the tables
    (out / "testdata").mkdir(parents=True, exist_ok=True)
    (out / "pytables.go").write_text(go_tables(), encoding="utf-8")
    tables: dict[str, Callable[[], Any]] = {
        "constants": constants,
        "hello": hellos,
        "locale": locales,
        "repr": reprs,
        "screen": screens,
        "dict": dicts,
        "hold": holds,
        "fallback": fallbacks,
        "config": configs,
        "json": jsons,
        "strip": strips,
        "lower": lowers,
        "rejoin": rejoins,
        "rupees": rupees,
    }
    for name, table in tables.items():
        rows = table()
        if isinstance(rows, dict):
            # One line per case, so a change to one shows as one.
            body = ",\n".join(f"{json.dumps(k)}: {dump(v)}" for k, v in rows.items())
            body = "{\n" + body + "\n}\n"
        else:
            body = dump(rows) + "\n"
        (out / "testdata" / f"{name}.json").write_text(body, encoding="ascii")


def dump(v: Any) -> str:
    if isinstance(v, list) and v:
        return "[\n" + ",\n".join(json.dumps(x, separators=(",", ":")) for x in v) + "\n]"
    return json.dumps(v)


if __name__ == "__main__":
    main()
