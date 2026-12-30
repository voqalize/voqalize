"""Records what the Python module answers, for the Go port's tests to match.

    cd demos && uv run --frozen --python 3.12 python ethics/backend-go/testdata/phrases.py

asks the real ``ethics/backend/spoken.py`` and writes ``phrases.json`` beside this
file, one row a line. ``--check`` only fails if the file would change. For a larger table
that is not committed, with other random phrases::

    … phrases.py --random 100000 --seed 2 --out big.json
    go test ./ethics/backend-go/spoken/ -table big.json

``--random`` is how many random phrases each function gets. A phrase that Python raises
for is left out and counted, by the kind of error, in what the script prints.
"""

# ruff: noqa: RUF001 - digits of other scripts are part of what this asks about.

from __future__ import annotations

import argparse
import asyncio
import itertools
import json
import random
import re
import sys
from collections import Counter
from collections.abc import AsyncGenerator, Callable, Iterable, Sequence
from pathlib import Path
from typing import Any

from voqalize_demos import discovery

from voqalize.sdk import Speech, SpeechChunk, SpeechEnd, SpeechStart

HERE = Path(__file__).resolve().parent
discovery._load_backend_package("ethics", HERE.parents[1] / "backend")

from voqalize_demos._loaded.ethics import brain, spoken  # noqa: E402

Row = list[Any]
raised: Counter[str] = Counter()

# ─── What to ask ─────────────────────────────────────────────────────────────

RRA = "\u095c"  # ड़ as one character; as two it is ड and NUKTA.
NUKTA = "\u093c"
CRORES = [f"करो{RRA}", f"करोड{NUKTA}", "करोड"]
DASHES = ["-", "\u2013", "\u2014"]
JOINERS = [f"{a}{j}{b}" for j in [*DASHES, "to", "से", "TO"] for a in ("", " ") for b in ("", " ")]
NUMBERS = [
    "0", "5", "12", "007", "100", "999", "1,250", "1,25,000", "12345678901", "1.25", "1.5", "8.65",
    "0.5", "0.75", "2.750", "16.8", "1.005", "5,", "1,,2", "1,2.5", "1.", "१२", "१.२५", "٣", "٣.٥",
    "１２", "𝟗", "५.5", "2²", "½",
]  # fmt: skip
SCALES = [
    "lakh", "lakhs", "lac", "lacs", "LACS", "Lakhs", "la\u212ah", "lakh\u017f", "crore", "crores", "cr",
    "Cr", "CR", "cr.", "L", "l", "लाख", *CRORES, "million", "lakhx", "crs", "lakhs\u0131", "लाखों", "K",
]  # fmt: skip
CURRENCIES = [
    "", "₹", "₹ ", "Rs", "Rs ", "Rs. ", "rs.", "R\u017f ", "INR ", "inr", "\u0130NR ", "\u0131nr ",
    "xRs ", "a₹", "$",
]  # fmt: skip
#: Spaces, stops and letters where Python and Go, or two ways to write a pattern, part.
ODD = [
    "\u00a0", "\u200b", "\u200d", "\x1c", "\x1f", "\x85", "\u2028", "\u3000", "\ufeff", "\n", "\t",
    "\u0130", "\u0131", "\u017f", "\u212a", "é", "e\u0301", "I\u0307", "ß", "ΑΣ", "²", "½", "_", "٣",
    "１", "𝟗", "०", NUKTA, "\u094d", "ॐ", "॥", "ॲ", "一", "😀",
]  # fmt: skip
SPEECH = [
    "5", "8", "12", "25", "50", "1.25", "1.5", "16.8", "1,25,000", "9.4", "3", "٣", "२", "१.५", "०",
    " ", " ", " ", " ", "  ", "\t", ".", ",", "%", "%", "?", "।", *DASHES, " to ", " to ", "to", "TO",
    "से", " से ", "₹", "₹", "₹", "Rs", "Rs.", "INR", "\u0130nr", "\u0131NR", "lakh", "lakhs", "lac", "lacs",
    "LACS", "crore", "crores", "Cr", "L", "L", "l", "लाख", "लाख", *CRORES, " lakh ", " crore ", " rupees",
    "rupees", "रुपये", " रुपए", "one", "six", "sixteen", "twenty", "ninety", "and", "point", "po\u0130nt",
    "x", "is", "का",
]  # fmt: skip
HEARD_COMMON = [
    "a", "an", "half", "and", "and", "point", "point", "of", "rs", "rupees", "ki", "people", "do",
    "to", "log", "lakh", "thousand", "hundred", "hazaar", "k", "लाख", "हज़ार", "सौ", "सवा", "डेढ़", "dedh",
    "sava", "saade", "paune", "about", "lagbhag", "लगभग", "10", "15", "1,500", "2.5", "25", "०", "२५", "٣",
    "3x", "k5", "five", "twenty", "nine", "zero",
]  # fmt: skip
HEARD_SPACE = [" "] * 16 + [
    ", ",
    ". ",
    "-",
    " - ",
    "",
    "\u2013",
    "; ",
    "? ",
    "! ",
    "। ",
    ".",
    ",",
    "  ",
]


def heard_words() -> list[str]:
    """Every word :func:`spoken.parse_amounts` knows."""
    tables: list[Iterable[str]] = [
        spoken._EN_WORDS, spoken._HI_WORDS, spoken._HI_LATIN, spoken._SCALES,
        spoken._WHOLE_FRACTIONS, spoken._PREFIX_FRACTIONS, sorted(spoken._APPROX),
    ]  # fmt: skip
    return [w for t in tables for w in t]


def one_character(words: str) -> str:
    """``words`` with each letter that has a nukta as one character (NFC never writes it so)."""
    for whole, two in ((RRA, "ड"), ("\u095d", "ढ"), ("\u095b", "ज"), ("\u0958", "क")):
        words = words.replace(two + NUKTA, whole)
    return words


def speech_phrases() -> list[str]:
    """What a model may write, each piece with each of its neighbours."""
    out = [f"{c}{n}{gap}{s}" for c in ("", "₹") for n in NUMBERS
            for s in ("lakh", "Lacs", "crore", "L", "लाख", *CRORES) for gap in ("", " ")]  # fmt: skip
    out += [
        f"Pay {c}{n} {s} now" for c in CURRENCIES for n in ("5", "1.25", "16.8") for s in SCALES
    ]
    for j in JOINERS:
        out += [f"8.65{p}{j}9.4%" for p in ("", "%", " %")]
        out += [
            f"{c}8{j}{d}12.5 {s}"
            for c in ("", "₹")
            for d in ("", "₹")
            for s in ("lakh", "crores", "लाख")
        ]
        out += [
            f"₹8 lakh{j}{n}"
            for n in ("₹12 lakh", "9", "six", "sixteen", "sixty lakh", "sixes", "x")
        ]
        out += [
            f"₹8 {CRORES[0]}{j}₹9 {CRORES[1]}",
            f"5{j}6L",
            f"₹5{j}6L",
            f"5,{j}₹6 cr",
            f"१०{j}१५%",
        ]
    for n in ("₹5", "5", "₹1.25"):
        out += [f"{n} {s}{gap}{w}" for s in ("lakh", "L", "लाख", "lacs") for gap in ("", " ", "\t")
                for w in ("rupees", "RUPEES", "rupeesx", "रुपये", "रुपए", "rupee")]  # fmt: skip
    for o in ODD:
        out += [f"₹5{o}lakh", f"{o}5 lakh", f"₹5 lakh{o}", f"5{o}%{o}-6%", f"{o}5-6%", f"5 to{o}₹6 lakh",
                f"5{o}to 6%", f"₹5{o}L", f"5 lakh - six{o}", f"5 lakh -{o}6", f"{o}₹1.5 cr"]  # fmt: skip
    out += [f"₹{'9' * n}{f} lakh" for n in (15, 16, 25, 290) for f in ("", ".5", ".1")]
    out += [
        f"₹{n}{f} crore"
        for n in ("0", "00", "1", "10", "4,5")
        for f in (".5", ".50", ".25", ".75", ".250", ".05", ".00000005")
    ]
    out += [
        "",
        " ",
        "₹",
        "Hello there.",
        "₹5 lakh to ₹8 lakh",
        "₹5-8 lakh, 9-10% and ₹1.2-3 cr",
        "5-6%-7%",
    ]
    return out


def heard_phrases() -> list[str]:
    """What a recogniser may write: every word alone, before and after others, and each
    way to say a fraction with each scale."""
    words = heard_words()
    scales = list(spoken._SCALES)
    out = [
        f"{w}{after}" for w in words for after in ("", " lakh", " do", " hundred five", ". lakh")
    ]
    out += [f"{a} {w} thousand people" for w in words for a in ("about", "two", "sava")]
    out += [one_character(w) + " लाख" for w in words if NUKTA in w]
    for s in scales:
        out += [f"{lead} {s}" for lead in ("a", "half", "half a", "half an", "a half", "one and a half",
                "one and half", "two hundred", "10,000", "2.5", "३.५", "saade teen", "paune", "paune do",
                "ek sau", "one point five", "point five", "the", "and", "एक सौ पचास")]  # fmt: skip
        out += [
            f"2 {s} and {tail}"
            for tail in ("5", "a half", "half", "five hundred", "do", "do sau", "people")
        ]
        out += [
            f"2 {s}{stop} 5 hundred"
            for stop in (",", ".", ";", "?", "!", "।", " ,", "..", "-", ":")
        ]
    for a, b in itertools.product(
        ["10", "ten", "das", "दस", "1.5"], ["15", "fifteen", "bees", "पंद्रह", "0"]
    ):
        out += [
            f"{a}{j}{b}{s}"
            for j in ("-", " to ", " से ", "\u2013", " ", ",", ", ")
            for s in (" thousand", "k", "")
        ]
    for w in ("around", "लगभग", "क़रीब", "aroundx"):
        out += [
            f"{w} {m} dedh hazaar"
            for m in ("", "of", "ki", "rs", "rs.", "rupees of", "₹", "the", "ka ki")
        ]
    for tail in (
        "five",
        "2 5",
        "twenty five",
        "25",
        "zero zero five",
        "٣",
        "five, six",
        "1,5",
        "ten",
        "x",
        "2.5",
    ):
        out += [f"sixteen point {tail} lakh", f"point {tail}", f"do point {tail} hazaar 7"]
    for o in ODD:
        out += [
            f"{o}5 lakh",
            f"do{o}lakh",
            f"5{o}lakh{o}5",
            f"{o}{o}dedh hazaar people",
            f"dedh hazaar{o}",
        ]
    for gap in (
        "to",
        "till",
        "or",
        "se",
        "से",
        "-",
        "\u2013",
        "\u2014",
        "and",
        "TO",
        "too",
        "to to",
        ",",
    ):
        for a, b in (
            ("80 lakh", "1 crore"), ("1", "1.5 crore"), ("1000", "2000"), ("2000", "1000"), ("5", "3 lakh"),
            ("51", "5 lakh"), ("50 lakh", "5 lakh"), ("51 lakh", "5 lakh"), ("around 5", "6 lakh"),
            ("5", "around 6 lakh"), ("ek lakh", "dedh lakh"), ("एक", "दो लाख"), ("sau", "do sau"),
            ("two hundred", "three hundred"), ("100", "2 hundred"), ("0.005", "7 k"), ("0.07", "7 k"), ("0.29", "1.5 lakh"), ("\u0130 5", "6 lakh"),
        ):  # fmt: skip
            out += [f"{a} {gap} {b}", f"{a}{gap}{b}"]
            out += [f"{lead} {a} {gap} {b}" for lead in ("between", "Between \n", "beech", "बीच", "in between",
                    "between the", "\u0130 between")]  # fmt: skip
    # Where one amount ends and the next begins.
    parts = ("80 lakh", "1.2 crore", "25 lakh", "5 thousand", "5", "do sau", "five hundred", "sava lakh",
             "saade teen lakh", "a lakh", "150", "99", "150 thousand")  # fmt: skip
    for a, b in itertools.product(parts, parts):
        out += [f"{a}{j}{b}" for j in (" ", " and ", ", ", " and a ")]
        out += [f"{a} {b} and {c}" for c in ("5 lakh", "2 thousand", "1 crore")]
    # Rounding: halves that are exact in binary, and those that are not.
    out += [
        f"{n} k"
        for n in ("0.000125", "0.000375", "0.001005", "0.002675", "1.0005", "0.0025", "0.0015")
    ]
    out += [f"{n} sau" for n in ("0.00125", "0.01005", "1.00005", "2.675")]
    out += [f"{'9' * n} lakh" for n in (15, 16, 17, 23, 310)] + [
        "1" * 400,
        "0.1 0.2 lakh",
        "0.7 0.1 crore 0.3",
    ]
    return out


SAID = [
    "dedh lakh", "one and a half thousand", "do hazaar", "sava do lakh", "15k", "2.5k", "12.5 sau k",
    "sawa sau", "a lack of staff", "99,999.99 and half", "2.5 hundred and half", "एक हज़ार", "डेढ़ लाख रुपये",
    "0.0015 k", "0.0025 thousand", "2 lakh", "0.99999 lakh", "1 to 1.5 crore", "5 to 3 lakh",
    "between 1000 and 2000", "15 lakh or dedh hazaar", "dedh hazaar, fifteen thousand", "150", "80 lakh se 1 crore",
    "80 lakh and 1.2 crore", "2 crore", "1.23456789 crore", "5, 6 lakh", "hello", "",
]  # fmt: skip


def turns() -> list[list[str]]:
    """Values are asked of each, see :func:`values`."""
    out = [[c] for c in SAID]
    out += [[a, b] for a in ("yes", "150 rupees", "2 lakh") for b in SAID]
    return [*out, [], ["ok", "sure", "pachees sau"], ["ok", "do hazaar", "pachees sau"]]


def values(heard: Sequence[str]) -> list[int]:
    """Those worth asking of ``heard``: how each amount in it begins, the amount, others."""
    out = {0, 1, 15, 150, -1, 1500000, 12345678}
    for h in (h for t in heard for h in spoken.parse_amounts(t) if h.value < 1e15):
        for v in (h.value, h.low or 0):
            digits = f"{v:g}".replace(".", "")
            out |= {int(d) for d in (digits[:1], digits[:2], digits[:3], digits) if d.isdigit()}
            out |= {round(v), int(v) + 1, int(v) - 1}
    return sorted(out)


def contact_phrases() -> list[str]:
    """A phone number or an email, whole and nearly."""
    out = [
        "9876501234", "987650123", "98765 01234", "98765-01234", "9 8 7 6 5 0 1 2 3 4", "9  876501234",
        "98765.01234", "+91 98765 01234", "x98765012345y", "९८७६५०१२३४", "9876५०१२३४", "٣٣٣٣٣٣٣٣٣٣",
        "SUT-4457760", "98765 -01234", "2 lakh 50 thousand", "a@b.c", "a@b", "@b.c", "a@.c", "a@b.", "a @b.c",
        "a@b .c", "a@b.c.d", "a@@.b", "asha@inkwell.example", "नाम@घर.भारत", "a@b\n.c", "it is at home",
    ]  # fmt: skip
    for w in (
        "at the rate",
        "at gmail",
        "gmail dot",
        "dot com",
        "gmail",
        "at the  rate",
        "at rate",
    ):
        for form in (w, w.upper(), w.title(), w.replace("i", "\u0130"), w.replace("i", "\u0131")):
            out += [form, f"asha {form} x", f"asha{form}", f"{form}x", f"{form}, {form}"]
            out += [f"{o}{form}" for o in ODD] + [f"{form}{o}" for o in ODD]
    for o in ODD:
        out += [
            f"98765{o}01234",
            f"98765{o}-01234",
            f"a{o}@b.c",
            f"a@{o}.c",
            f"a@b.{o}",
            f"{o}@{o}.{o}",
        ]
    return out


CONTACT = [
    "0", "5", "98", "765", "९", "٣", " ", " ", "-", "@", "@", ".", ".", "a", "b", "at", "the", "rate", "at ",
    "at the rate", " at gmail", "gmail dot ", "dot com", "\u0130", "x", ",", "है",
]  # fmt: skip


def random_contact(rng: random.Random) -> str:
    pool = CONTACT[:9] if rng.random() < 0.4 else CONTACT
    return "".join(
        rng.choice(ODD) if rng.random() < 0.05 else rng.choice(pool)
        for _ in range(rng.randint(2, 12))
    )


def random_speech(rng: random.Random) -> str:
    odd = 0.05
    return "".join(
        rng.choice(ODD) if rng.random() < odd else rng.choice(SPEECH)
        for _ in range(rng.randint(2, 12))
    )


def random_heard(rng: random.Random) -> str:
    words = heard_words()
    out = ""
    for _ in range(rng.randint(1, 9)):
        roll = rng.random()
        out += rng.choice(ODD if roll < 0.04 else words if roll < 0.45 else HEARD_COMMON)
        out += rng.choice(HEARD_SPACE)
    if rng.random() < 0.1:
        out = one_character(out)
    return out.upper() if rng.random() < 0.05 else out


def random_character(rng: random.Random) -> str:
    """Any character of any script, but for the surrogates."""
    return chr(rng.choice([rng.randrange(0xD800), rng.randrange(0xE000, 0x110000)]))


def cut(text: str, rng: random.Random) -> list[str]:
    """``text`` in pieces as a model might stream it, an empty one now and then."""
    at = sorted(rng.randint(0, len(text)) for _ in range(rng.randint(0, max(1, len(text) // 3))))
    return [text[a:b] for a, b in itertools.pairwise([0, *at, len(text)])]


# ─── What Python answers ─────────────────────────────────────────────────────


def rows(ask: Callable[[Any], Row], questions: Iterable[Any]) -> list[Row]:
    """A row for each question that Python has an answer to."""
    out: list[Row] = []
    for q in questions:
        try:
            out.append(ask(q))
        except (ValueError, OverflowError) as e:
            raised[f"{ask.__name__} {type(e).__name__}"] += 1
    return out


def text(phrase: str) -> Row:
    """The phrase, then what is said of it in English and in Hindi; null if the same."""
    said = [spoken.speak_text(phrase, lang) for lang in ("en", "hi")]
    return [phrase, *(None if s == phrase else s for s in said)]


def amounts(phrase: str) -> Row:
    """The phrase, its note, and its amounts. A value is a text, as JSON has no infinity."""
    found = [
        [repr(h.value), None if h.low is None else repr(h.low), h.said, h.scaled, h.approx]
        for h in spoken.parse_amounts(phrase)
    ]
    return [phrase, spoken.amounts_note(phrase), found]


def reconciled(question: tuple[int, list[str]]) -> Row:
    value, heard = question
    return [value, heard, *spoken.reconcile(value, heard)]


def contact(phrase: str) -> Row:
    said = brain._SPOKEN_PHONE.search(phrase) or brain._SPOKEN_EMAIL.search(phrase)
    return [phrase, bool(said)]


def speaker(question: tuple[list[str], list[list[str]]]) -> Row:
    """The languages, one for each time it is asked and then from the first again; the
    pieces of each unit; and the pieces that come out of each."""
    langs, units = question
    ask = itertools.cycle(langs)

    async def speech() -> AsyncGenerator[Speech, None]:
        for unit in units:
            yield SpeechStart()
            for piece in unit:
                yield SpeechChunk(piece)
            yield SpeechEnd()

    async def play() -> list[list[str]]:
        out: list[list[str]] = []
        async for event in spoken.SpokenAmounts(lambda: next(ask)).wrap(speech()):
            if isinstance(event, SpeechStart):
                out.append([])
            elif isinstance(event, SpeechChunk):
                out[-1].append(event.text)
        return out

    return [langs, units, LOOP.run_until_complete(play())]


def ranges(pattern: str) -> list[list[int]]:
    """The characters that ``pattern`` matches, as first and last of each run."""
    found = re.findall(f"{pattern}+", "".join(map(chr, [*range(0xD800), *range(0xE000, 0x110000)])))
    return [[ord(run[0]), ord(run[-1])] for run in found]


def table(seed: int, count: int) -> dict[str, list[Any]]:
    rng = random.Random(seed)
    speech = [random_speech(rng) for _ in range(count)]
    heard = [random_heard(rng) for _ in range(count)]
    if count > 10_000:  # Python raises for some of these, which says when.
        for phrases, scale in ((speech, " lakh"), (heard, " k")):
            phrases += [
                f"₹{'7' * rng.randint(20, 5000)}{rng.choice(['', '.5', '.1'])}{scale}"
                for _ in range(300)
            ]
        speech += [
            f"₹5{random_character(rng)}{random_character(rng)}lakh{random_character(rng)}"
            for _ in range(count)
        ]
        heard += [f"{random_character(rng)}2 lakh{random_character(rng)}5" for _ in range(count)]
    streams: list[tuple[list[str], list[list[str]]]] = []
    for phrase in [*speech_phrases()[::12], *speech[: count // 2]]:
        langs = rng.choice([["en"], ["hi"], ["en", "hi"]])
        units = [cut(phrase, rng)]
        if rng.random() < 0.1:
            units.append(cut(random_speech(rng), rng))
        streams.append((langs, units))
    said = [
        *turns(),
        *([random_heard(rng) for _ in range(rng.randint(1, 3))] for _ in range(count // 30)),
    ]
    digits = [ord(c) for c in map(chr, range(0x110000)) if c.isdecimal()]
    if [int(chr(c)) for c in digits] != [i % 10 for i in range(len(digits))]:
        sys.exit("digits are not in runs of ten")
    return {
        "word_chars": ranges(r"\w"),
        "spaces": ranges(r"\s"),
        "zeros": digits[::10],
        "text": rows(text, dict.fromkeys([*speech_phrases(), *speech])),
        "amounts": rows(amounts, dict.fromkeys([*heard_phrases(), *heard])),
        "reconciled": rows(reconciled, ((n, t) for t in said for n in values(t))),
        "contact": rows(
            contact,
            dict.fromkeys(
                [*contact_phrases(), *(random_contact(rng) for _ in range(count // 2)), *heard]
            )
            if count > 10_000
            else dict.fromkeys(
                [*contact_phrases(), *(random_contact(rng) for _ in range(count // 4))]
            ),
        ),
        "speaker": rows(speaker, streams),
    }


# ─── The file ────────────────────────────────────────────────────────────────


def write(tables: dict[str, list[Any]]) -> str:
    """JSON with a row a line, and what cannot be seen on a screen escaped."""

    def line(row: Any) -> str:
        dumped = json.dumps(row, ensure_ascii=False, separators=(",", ":"))
        return "".join(c if c.isprintable() or c > "\uffff" else f"\\u{ord(c):04x}" for c in dumped)

    parts = [
        f'"{name}": [\n' + ",\n".join(map(line, found)) + "\n]" for name, found in tables.items()
    ]
    return "{\n" + ",\n".join(parts) + "\n}\n"


def main() -> None:
    parser = argparse.ArgumentParser(description="Record what spoken.py answers.")
    parser.add_argument("--check", action="store_true", help="fail if the file would change")
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument("--random", type=int, default=2600, help="random phrases for each function")
    parser.add_argument("--out", type=Path, default=HERE / "phrases.json")
    args = parser.parse_args()

    tables = table(args.seed, args.random)
    made = write(tables)
    if args.check:
        if not args.out.exists() or args.out.read_text(encoding="utf-8") != made:
            sys.exit(f"{args.out} is out of date: run this without --check")
    else:
        args.out.write_text(made, encoding="utf-8")
    print({name: len(found) for name, found in tables.items()}, f"{len(made.encode()):,} bytes")
    if raised:
        print("Python raised:", dict(raised))


LOOP = asyncio.new_event_loop()
if __name__ == "__main__":
    main()
    LOOP.close()
