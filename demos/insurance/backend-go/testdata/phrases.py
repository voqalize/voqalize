"""Records what the Python module answers about amounts, for the Go port's tests to match.

    cd demos && uv run --frozen --python 3.12 python insurance/backend-go/testdata/phrases.py

asks the real ``insurance/backend/amounts.py`` and writes ``phrases.json`` beside this
file, one row a line. ``--check`` only fails if the file would change. For a larger table
that is not committed, with other random phrases::

    … phrases.py --random 100000 --seed 2 --out /tmp/big.json
    go test ./insurance/backend-go/amounts/ -table /tmp/big.json

``--random`` is how many random phrases each function gets. Where Python raises, the row
has the error's text after a "!".
"""

# ruff: noqa: RUF001 - digits of other scripts are part of what this asks about.

from __future__ import annotations

import argparse
import itertools
import json
import random
import sys
from collections.abc import Callable, Iterable
from pathlib import Path
from typing import Any

from voqalize_demos import discovery

HERE = Path(__file__).resolve().parent
discovery._load_backend_package("insurance", HERE.parents[1] / "backend")

from voqalize_demos._loaded.insurance import amounts  # noqa: E402

# ─── What to ask ─────────────────────────────────────────────────────────────

RRA = "\u095c"  # ड़ as one character; as two it is ड and a nukta.
NUMBERS = [
    "0", "1", "2", "5", "12", "15", "99", "007", "100", "105", "999", "1,250", "1,50,000", "1,00,00,000",
    "12345678", "1.25", "1.5", "2.5", "0.5", "0.75", "13.6", "99.75", "1.005", "150.5", "5,", "1,,2",
    "1,2.5", "1.", "1.2.3", "1,0500", "12,34", "१२", "१.२५", "१,५०,०००", "٣", "٣.٥", "１２", "𝟗", "५.5", "2²", "½",
    "2500", "2,500", "99,750", "31,395",
]  # fmt: skip
WRITTEN_UNITS = [
    "lakh", "lakhs", "lac", "lacs", "LACS", "Lakhs", "crore", "crores", "cr", "Cr", "CR", "cr.", "L", "l",
    "k", "K", "thousand", "लाख", "करोड़", f"करो{RRA}", "करोड", "हज़ार", "हजार", "लाखों", "crs", "Lx", "हज़ारों",
    "लाख।", "million",
]  # fmt: skip
MARKS = ["₹", "₹ ", "Rs", "Rs ", "Rs.", "Rs. ", "INR ", "INR", "xRs ", "₹\u00a0", "रु ", "$", "rs "]
TAILS = [" rupees", " rupee", " रुपये", " रुपए", "  rupees", " rupeesx", "rupees", " रुपया", " a year"]
AROUND = [
    "",
    " ",
    ".",
    ",",
    "-",
    "/",
    "a",
    "।",
    "?",
    "\n",
    "\u00a0",
    "\t",
    "₹",
    "_",
    "क",
    "ा",
    "é",
    "\u0301",
]

UNITS = [*amounts._UNITS, "Lakh", "LAKH", "Crore", "karod."]
COUNTS = [*amounts._NUMBER_WORDS, "One", "TWO"]
CHANGES = [*amounts._SHIFTS, *amounts._WHOLE_FRACTIONS, "half", "quarter", "three quarters"]
FILLERS = [
    *amounts._APPROX, "and", "and a half", "point", "of", "no sorry", "rupees", "rs", "Rs.", "₹", "inr",
    "रुपये", "रुपया", "रु.", "rupaye", "rupayx", "rsx", "between", "Between", "xbetween", "ébetween", "to", "To", "or",
    "se", "\u017fe", "till", "t\u0130ll", "unt\u0131l", "until", "upto", "up to", "से", "या", "तक", "-", "\u2013", "\u2014",
    "I", "do", "it", "about.", "é", "।", "\n",
]  # fmt: skip


def pick(rng: random.Random, *lists: list[str]) -> str:
    return rng.choice(rng.choice(lists))


def random_heard(rng: random.Random) -> str:
    out = ""
    for _ in range(rng.randint(1, 8)):
        out += pick(rng, NUMBERS, COUNTS, COUNTS, UNITS, UNITS, CHANGES, FILLERS, FILLERS)
        out += rng.choice([" ", " ", " ", " ", " ", "", "  ", ", ", ".", "-", "\u00a0"])
    return out


def random_written(rng: random.Random) -> str:
    out = ""
    for _ in range(rng.randint(1, 4)):
        out += rng.choice([*AROUND, "कुल ", "Your premium is ", "to "]) + rng.choice(["", *MARKS])
        out += (
            rng.choice(NUMBERS)
            if rng.random() < 0.7
            else f"{rng.randint(0, 10 ** rng.randint(1, 8)):,}"
        )
        if rng.random() < 0.6:
            out += rng.choice(["", " ", " ", " ", "\u00a0", "  "]) + rng.choice(WRITTEN_UNITS)
        if rng.random() < 0.3:
            out += rng.choice(TAILS)
        out += rng.choice(AROUND)
    return out


def heard_phrases() -> Iterable[str]:
    yield from [
        "",
        " ",
        "no idea",
        "paune 0",
        "9" * 320,
        "1 to " + "9" * 320,
        "9" * 30,
        "half",
        "a",
        "do",
        "\u0130 5 lakh",
    ]
    for number, unit in itertools.product(NUMBERS, ["", *UNITS]):
        yield f"{number}{unit}"
        yield f"{number} {unit}"
    for count, unit in itertools.product(COUNTS, ["", "lakh", "सौ", "lakhs."]):
        yield f"{count} {unit}"
        yield f"{count} point {count} {unit}"
    for change, count, unit in itertools.product(
        CHANGES, ["", "do", "teen", "2", "a", "एक"], ["", "lakh", "sau"]
    ):
        yield f"{change} {count} {unit}"
        yield f"{count} {unit} and {change}"
        yield f"{count} and {change} {unit}"
    for joiner in [
        "to",
        "or",
        "se",
        "till",
        "until",
        "upto",
        "up to",
        "से",
        "या",
        "तक",
        "-",
        "\u2013",
        " - ",
        "and",
    ]:
        for low, high in [
            ("1", "1.5 lakh"),
            ("1 lakh", "2"),
            ("50", "60 thousand"),
            ("1", "50 lakh"),
            ("2", "1 lakh"),
            ("one", "one and a half lakh"),
            ("15 lakh", "a hundred"),
            ("1", "2 or 3 lakh"),
            ("80 thousand", "1 lakh"),
            ("5", "50 thousand"),
            ("5", "49 thousand"),
        ]:
            for text in (
                f"{low} {joiner} {high}",
                f"{low}{joiner}{high}",
                f"between {low} {joiner} {high}",
            ):
                yield text
                yield f"about {text}.\n"


def written_phrases() -> Iterable[str]:
    yield from [
        "",
        "₹" + "9" * 320,
        "9" * 320 + " lakh",
        "₹2,500 crore rupees",
        "1999.5 crore",
        "9999 crore",
        "10000 crore",
    ]
    for number, mark in itertools.product(NUMBERS, ["", *MARKS]):
        for unit in ["", " lakh", " करोड़", "k"]:
            yield f"{mark}{number}{unit}"
    for mark, unit, tail in itertools.product(["", "₹", "Rs "], WRITTEN_UNITS, ["", *TAILS]):
        yield f"It is {mark}1.25 {unit}{tail}."
        yield f"{mark}7{unit}{tail}"
    for before, after in itertools.product(AROUND, AROUND):
        yield f"x{before}₹1,50,000{after}y{before}2 lakh{after}"
        yield f"{before}Rs 5{after}{before}1,500{after}"


def numbers(rng: random.Random, count: int) -> Iterable[float]:
    yield from range(1200)
    for size, quarters in itertools.product((1_000, 100_000, 10_000_000), range(1, 420)):
        yield size * quarters // 4
    yield from (
        0.5,
        1.5,
        2.5,
        99_750.4,
        1e10,
        1.99e10,
        2e10,
        1.1e11,
        9.9e10,
        1e11,
        -5,
        -0.4,
        1e20,
        float("inf"),
    )
    for _ in range(count):
        yield rng.randint(0, 10 ** rng.randint(3, 11))


# ─── What Python says ────────────────────────────────────────────────────────


def asked(ask: Callable[[], Any]) -> Any:
    try:
        return ask()
    except (IndexError, OverflowError) as err:
        return f"!{err}"


def parsed(text: str) -> Any:
    heard = amounts.parse(text)
    if heard is None:
        return None
    return [str(heard.rupees), heard.approx, None if heard.low is None else str(heard.low)]


def cut(text: str, rng: random.Random) -> list[str]:
    places = sorted({rng.randint(0, len(text)) for _ in range(rng.randint(0, 6))})
    return [text[a:b] for a, b in zip([0, *places], [*places, len(text)], strict=True) if a < b]


def streamed(pieces: list[str], lang: str) -> list[str]:
    """What comes out for each piece, and for the end of the unit last."""
    stream = amounts.SpokenAmounts(lang)
    return [*(stream.feed(p) for p in pieces), stream.flush()]


def table(seed: int, count: int) -> dict[str, list[Any]]:
    rng = random.Random(seed)
    heard = dict.fromkeys([*heard_phrases(), *(random_heard(rng) for _ in range(count))])
    written = dict.fromkeys([*written_phrases(), *(random_written(rng) for _ in range(count))])
    streams = [cut(random_written(rng), rng) for _ in range(count)]
    return {
        "heard": [[t, asked(lambda t=t: parsed(t))] for t in heard],
        "written": [
            [
                t,
                *(
                    asked(lambda t=t, lang=lang: amounts.speakable(t, lang))
                    for lang in ("en", "hi")
                ),
            ]
            for t in written
        ],
        "streamed": [
            [p, *(asked(lambda p=p, lang=lang: streamed(p, lang)) for lang in ("en", "hi"))]
            for p in streams
        ],
        "words": [
            [
                repr(float(n)),
                asked(lambda n=n: amounts.words(n, "en")),
                asked(lambda n=n: amounts.words(n, "hi")),
                asked(lambda n=n: amounts.words(n, "hi", rupees=False)),
            ]
            for n in dict.fromkeys(numbers(rng, count))
        ],
    }


# ─── The file ────────────────────────────────────────────────────────────────


def write(tables: dict[str, list[Any]]) -> str:
    """JSON with a row a line, and what cannot be seen on a screen escaped."""

    def line(row: Any) -> str:
        dumped = json.dumps(row, ensure_ascii=False, separators=(",", ":"))
        return "".join(c if c.isprintable() or c > "\uffff" else f"\\u{ord(c):04x}" for c in dumped)

    parts = [
        f'"{name}": [\n' + ",\n".join(map(line, rows)) + "\n]" for name, rows in tables.items()
    ]
    return "{\n" + ",\n".join(parts) + "\n}\n"


def main() -> None:
    parser = argparse.ArgumentParser(description="Record what amounts.py answers.")
    parser.add_argument("--check", action="store_true", help="fail if the file would change")
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument("--random", type=int, default=800, help="random phrases for each function")
    parser.add_argument("--out", type=Path, default=HERE / "phrases.json")
    args = parser.parse_args()

    tables = table(args.seed, args.random)
    made = write(tables)
    if args.check:
        if not args.out.exists() or args.out.read_text(encoding="utf-8") != made:
            sys.exit(f"{args.out} is out of date: run this without --check")
    else:
        args.out.write_text(made, encoding="utf-8")
    print({name: len(rows) for name, rows in tables.items()}, f"{len(made.encode()):,} bytes")


if __name__ == "__main__":
    main()
