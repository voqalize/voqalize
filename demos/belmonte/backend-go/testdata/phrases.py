"""Records what the Python modules answer, for the Go port's tests to match.

    cd demos && uv run --frozen --python 3.12 python belmonte/backend-go/testdata/phrases.py

asks the real ``belmonte/backend`` and writes ``phrases.json`` beside this file, one row a
line. ``--check`` only fails if the file would change. For a larger table that is not
committed, with other random questions::

    … phrases.py --random 20000 --seed 2 --out /tmp/big.json
    BELMONTE_TABLE=/tmp/big.json go test ./belmonte/backend-go/...

``--random`` is how many random questions each table gets. A question that Python raises
for is left out and counted, by the kind of error, in what the script prints.

The table ``calls`` holds whole calls: a stay, and tools one after the other with random
arguments. Of each it keeps what the tool returned, the moves it made, the brain's own
lines, and the note on the stay after it. ``night`` holds more, at hours that neither of
the demo's days has.
"""

# ruff: noqa: RUF001 - digits of other scripts are part of what this asks about.

from __future__ import annotations

import argparse
import asyncio
import itertools
import json
import random
import sys
from collections import Counter
from collections.abc import AsyncGenerator, Callable
from pathlib import Path
from typing import Any

from openai import AsyncOpenAI
from pydantic import BaseModel
from voqalize_demos import discovery

from voqalize.sdk import Speech, SpeechChunk, SpeechEnd, SpeechStart

HERE = Path(__file__).resolve().parent
discovery._load_backend_package("belmonte", HERE.parents[1] / "backend")

from voqalize_demos._loaded.belmonte import brain, hotel, spoken  # noqa: E402

Row = list[Any]
raised: Counter[str] = Counter()

GAPS = [" ", " ", " ", " ", "  ", "-", "_", ", ", ".", "", "\t", "\u00a0", "\x1c", "\u0301"]
ODD = ["İ", "ß", "Σ", "é", "٣", "७", "²", "½", "'", '"', "\\", "\n", ":", "$5", "", "ﬁ", "\u200d"]


#: Beside a word, a space or a number: marks, letters, digits, numbers that are none, signs
#: of no width, and the spaces that only Python's \\s has or has not.
BESIDE = [
    "\u0301", "\u0903", "\u200b", "\u200d", "\ufeff", "\u2060", "\u203f", "\u00b2", "\u00bd", "\u2167",
    "\u3007", "\u4e00", "\u00aa", "\u02b0", "\x1c", "\x1f", "\x85", "\u00a0", "\u180e", "\u2028", "\u3000",
    "\uff15", "\u0966", "\u0660", "\U0001d7ce",
]  # fmt: skip


def ask(f: Callable[..., Any], *args: Any) -> list[Any]:
    """``[answer]``, or nothing when Python raises."""
    try:
        return [f(*args)]
    except Exception as e:
        raised[f"{f.__name__}: {type(e).__name__}"] += 1
        return []


def jumble(rng: random.Random, words: list[str], most: int = 4) -> str:
    """Some of ``words``, joined in ways a model or a guest might not."""
    out = ""
    for i in range(rng.randint(1, most)):
        word = rng.choice(ODD) if rng.random() < 0.04 else rng.choice(words)
        word = rng.choice([word, word, word, word.upper(), word.title()])
        out += (rng.choice(GAPS) if i else "") + word
    return out


# ─── The voice, and times and days ───────────────────────────────────────────

NUMBERS = [
    str(n) for n in (0, 1, 2, 3, 5, 7, 8, 9, 10, 11, 12, 13, 20, 23, 24, 25, 27, 30, 31, 45, 59)
]
NUMBERS += [
    "60",
    "99",
    "05",
    "007",
    "100",
    "304",
    "0304",
    "516",
    "730",
    "1108",
    "1400",
    "1412",
    "1930",
]
NUMBERS += ["2460", "9999", "14123", "٣٠٤", "१२", "𝟏𝟐", "1²"]
TIME_WORDS = [
    *spoken._WORD_NUM,
    *NUMBERS,
    "past",
    "to",
    "oh",
    "pm",
    "am",
    "p.m.",
    "a m",
    "p m",
    "noon",
]
TIME_WORDS += ["midday", "midnight", "now", "right now", "asap", "tonight", "evening", "morning"]
TIME_WORDS += [
    "afternoon",
    "at",
    "o'clock",
    "7:30",
    "19:30",
    "24:00",
    "24:30",
    "7:60",
    "7:3",
    "07:05",
]
TIME_WORDS += ["7pm", "12:15", "thirty", "around", "x"]
DATE_WORDS = [*spoken._DAYS, *(d[:3] for d in spoken._DAYS), *spoken._MONTHS, *NUMBERS]
DATE_WORDS += [
    "november",
    "December",
    "february",
    "march",
    "today",
    "tomorrow",
    "day after tomorrow",
]
DATE_WORDS += [
    "tonight",
    "1st",
    "2nd",
    "3rd",
    "24th",
    "25th",
    "26th",
    "31st",
    "2026-11-27",
    "2026-02-30",
]
DATE_WORDS += ["the", "next", "this", "of", "morning", "now", "someday", "marina", "10ths"]


def times(rng: random.Random, n: int) -> list[Row]:
    said = [
        f"{w}{half}" for w in TIME_WORDS for half in ("", " pm", " am", " in the evening", " p.m.")
    ]
    said += [f"{a} {b} {c}" for a in ("half", "quarter", "five", "ten", "") for b in ("past", "to", "")
             for c in spoken._ONES]  # fmt: skip
    said += [f"{h}{m}{x}" for h in range(26) for m in ("", ":00", ":05", ":59", "00", "30", " 15")
             for x in ("", " am", " pm")]  # fmt: skip
    said += [jumble(rng, TIME_WORDS) for _ in range(n)]
    said += [t for c in BESIDE for t in (f"7{c}pm", f"{c}7:30 am{c}", f"five{c}ten", f"{c}:30")]
    return [
        [s, *plain, *with_now]
        for s in dict.fromkeys(said)
        if (plain := ask(spoken.parse_time, s)) and (with_now := ask(spoken.parse_time, s, "14:40"))
    ]


def dates(rng: random.Random, n: int) -> list[Row]:
    said = [*DATE_WORDS, "", " ", "this evening", "tomorrow night"]
    said += [f"{m} {d}" for m in ("", *spoken._MONTHS) for d in range(33)]
    said += [jumble(rng, DATE_WORDS) for _ in range(n)]
    today = ("2026-11-25", "2026-11-25", "2026-12-31", "2027-03-01", "2028-02-29")
    return [
        [s, day, *got]
        for s in dict.fromkeys(said)
        for day in [rng.choice(today)]
        if (got := ask(spoken.parse_date, s, day))
    ] + [
        [s, "2026-11-25", *ask(spoken.parse_date, s, "2026-11-25")]
        for c in BESIDE
        for s in (f"nov{c}27", f"{c}27th", f"{c}today{c}", f"1{c}")
    ]


SPEECH = [
    "room",
    "Room",
    "ROOM",
    "rooms",
    "bathroom",
    "rOOm",
    "your",
    "is",
    "key",
    *NUMBERS,
    "$18.50",
]
SPEECH += ["room 1412", "Room 0516", "room\n304", "room 14123", "7:30 PM", "room 304.", "room 304b"]


def texts(rng: random.Random, n: int) -> list[Row]:
    said = [f"room {i}" for i in range(0, 10000, 7)] + [f"room {i:04}" for i in range(0, 1000, 13)]
    said += [f"{a}{b}{c}{d}" for a in ("", "x", "é", "_") for b in ("room", "Room", "ROOM", "RooM")
             for c in (" ", "", "\u00a0", " \t", "\x1f") for d in ("304", "1412!", "14123", "30", "304_")]  # fmt: skip
    said += [jumble(rng, SPEECH, 7) for _ in range(n)]
    said += [t for c in BESIDE for t in (f"room{c}304", f"{c}room 1412", f"Room 0516{c}")]
    said += [
        f"room {a}{b}" for a in "0\u0966\u0660" for b in ("04", "\u0966", "34", "\u096600", "012")
    ]
    return [[s, *got] for s in dict.fromkeys(said) if (got := ask(spoken.speak_text, s))]


def speakers(rng: random.Random, n: int) -> list[Row]:
    """Units in pieces, and the pieces that reach the voice."""

    async def heard(units: list[list[str]]) -> list[list[str]]:
        async def speech() -> AsyncGenerator[Speech, None]:
            for unit in units:
                yield SpeechStart()
                for piece in unit:
                    yield SpeechChunk(piece)
                yield SpeechEnd()

        out: list[list[str]] = []
        async for event in spoken.Spoken().wrap(speech()):
            if isinstance(event, SpeechStart):
                out.append([])
            elif isinstance(event, SpeechChunk):
                out[-1].append(event.text)
        return out

    rows: list[Row] = []
    for _ in range(n):
        units: list[list[str]] = []
        for _ in range(rng.randint(1, 3)):
            text = jumble(rng, SPEECH, 9)
            cuts = sorted(rng.randint(0, len(text)) for _ in range(rng.randint(0, 6)))
            units.append([text[a:b] for a, b in itertools.pairwise([0, *cuts, len(text)])])
        rows.append([units, asyncio.run(heard(units))])
    return rows


# ─── The rules ───────────────────────────────────────────────────────────────


def amounts(rng: random.Random, n: int) -> list[Row]:
    of = [0.0, 0.005, 0.015, 1.005, 2.675, 999.995, 1000, 1234567.891, -389, -0.004, -1234.5, 1e15]
    of += [rng.uniform(-1e4, 1e4) for _ in range(n // 2)]
    of += [rng.randint(-(10**7), 10**7) / 1000 for _ in range(n // 2)]
    return [[x, hotel.money(x)] for x in of]


def clocks() -> list[Row]:
    return [[hotel.hhmm(n), hotel.clock(hotel.hhmm(n))] for n in range(24 * 60 + 61)]


def days() -> list[Row]:
    return [[d, hotel.day(d)] for d in hotel.dates_between("2026-01-01", "2028-12-31")]


def slots() -> list[Row]:
    return [
        [scenario, tid, d, pref, hotel.spa_slots(hotel.Stay.of(scenario), tid, d, pref)]
        for scenario in hotel.SCENARIOS
        for tid, t in hotel.TREATMENTS.items()
        for d in hotel.dates_between("2026-11-24", "2026-11-29")
        for pref in ("any", "female", "male", *t["therapists"])
    ]


def rooms() -> list[Row]:
    return [
        [f, b, q, hotel.assign_room(f or None, b or None, q)["room"]]
        for f in ("", "high", "low", "any")
        for b in ("", "king", "queens", "bunk")
        for q in (False, True)
    ]


# ─── Whole calls ─────────────────────────────────────────────────────────────


def names(rows: Any, key: str = "name") -> list[str]:
    return [r[key] for r in rows]


def words_of(*sources: Any) -> list[str]:
    """The strings in ``sources`` and each of their words."""
    out: list[str] = []
    for source in sources:
        if isinstance(source, str):
            out += [source, *source.split()]
        else:
            for s in source:
                out += words_of(s)
    return list(dict.fromkeys(out))


FILLER = ["the", "a", "my", "please", "one", "it", "some", "u", "of"]
ITEM_WORDS = {
    o: words_of(names(hotel.ITEMS[o].values())) + list(hotel.ITEMS[o]) for o in hotel.ITEMS
}
CHOICES = [x for g in hotel.GROUPS.values() for cid, label, _ in g["choices"] for x in (cid, label)]
CHOICES += [
    "glass",
    "bottle",
    "size:bottle",
    "side:fries",
    "side:",
    ":fries",
    "nope:fries",
    "Medium-rare",
]
FOLIO = [ln for s in hotel.SCENARIOS.values() for ln in s["folio"]]
LAYOUTS = ["boardroom", "u-shape", "U", "classroom", "theatre", "theater", "banquet", "round"]

#: What each argument is made from, by tool and then for any tool.
WORDS: dict[str, list[str]] = {
    "hotel_info.topic": words_of(brain._TOPICS.values(), names(hotel.INFO.values(), "title")) + FILLER,
    "arrival": [*TIME_WORDS, "I'm here", "arrived", "lobby", "right away"],
    "floor": [*words_of(brain._FLOORS.values()), *FILLER],
    "bed": ["king", "queens", "queen", "two", "beds", *FILLER],
    "charge": words_of(names(FOLIO, "label"), names(FOLIO, "id"), names(FOLIO, "category")) + FILLER,
    "outlet": ["dining", "bar", "drinks", "wine", "food", "In-room dining", "beer", "cocktail"],
    "section": [*words_of(names(hotel.SECTIONS["dining"].values(), "label"), names(hotel.SECTIONS["bar"].values(), "label")), "zero-proof", "xyz"],
    "search": [*brain._ALLERGENS, "gluten free", "gluten-free", "celiac", "vegan", "vegetarian", "veggie",
               "no nuts", "non alcoholic", "zero", "mocktail", "of", "salmon", "burger", "red", "cheese"],
    "item": ITEM_WORDS["dining"] + ITEM_WORDS["bar"] + FILLER,
    "choices": CHOICES,
    "deliver_to": ["room", "cabana", "pool", "my"],
    "cabana": ["1", "8", "9", " 3 ", "four"],
    "category": ["massage", "massages", "facial", "facials", "ritual", "nails", "nail", "spa"],
    "treatment": words_of(names(hotel.TREATMENTS.values())) + list(hotel.TREATMENTS) + ["50", "80", "minute", "90"],
    "therapist": [*names(hotel.THERAPISTS.values()), "female", "male", "a man", "woman", "lady", "any", "guy"],
    "find_activities.kind": ["pools", "kids", "golf", "sport", "tennis", "fitness", "yoga", "class", "tours",
                             "music", "tonight", "live", "chess"],
    "place": [*words_of(names(hotel.ACTIVITIES.values()), names(hotel.PLACES.values())), "smore", "kids", "jazz"],
    "activity": words_of(names(hotel.ACTIVITIES.values())) + list(hotel.ACTIVITIES) + ["hiit", "kids", "music"],
    "layout": LAYOUTS + FILLER,
    "room": words_of(names(hotel.ROOMS.values())) + list(hotel.ROOMS) + FILLER,
    "block": ["morning", "afternoon", "full day", "hours", "full", "after lunch", "hourly"],
    "catering": [*words_of(names(hotel.MEETINGS["catering"])), "coffee", "snack", "soup"],
    "av": ["extra mics", "recording", "AV technician", "tech", "record", "microphone", "lights"],
    "visitor": [*words_of(names(hotel.VISITORS["pending"])), "v-chen", "Bo", "courier", *FILLER],
    "meet": ["room", "lobby", "wait", "up"],
    "kind": ["housekeeping", "maintenance", "wakeup", "wake-up", "valet", "transport", "lost_found", "towels",
             "broken", "ac", "my car", "taxi", "ride", "lost", "jacket", "airport", "left", "song", "clean"],
    "items": words_of(names(hotel.REQUESTS["housekeeping"]["items"], "label"),
                      names(hotel.REQUESTS["housekeeping"]["items"], "id")),
    "issue": words_of(names(hotel.REQUESTS["maintenance"]["issues"], "label"),
                      names(hotel.REQUESTS["maintenance"]["issues"], "id")) + FILLER,
    "option": ["house car", "airport sedan", "taxi", "cab", "shuttle", "bike"],
    "details": ["", " ", "a scarf", "to the airport", "by cab", "It's \"loud\""],
    "date": DATE_WORDS,
}  # fmt: skip
for time_field in ("time", "start", "from_time", "to_time"):
    WORDS[time_field] = TIME_WORDS

INTEGERS = {"tip_percent": [0, 10, 15, 20, 12], "hours": [0, 1, 2, 3, 5, 14, -2], "guests": [1, 2, 4, 5, 20],
            "quantity": [1, 1, 2, 3, 20], "headcount": [0, 1, 8, 10, 14, 24, 60, 61, 180, 220, 400]}  # fmt: skip
#: Times and days that mostly are ones, so that a call gets past them.
LIKELY = {"date": ["today", "tomorrow", "Friday", "Nov 28", "2026-11-26", "2026-11-30"],
          "time": ["9 am", "noon", "1 pm", "2 pm", "17:00", "6 pm", "7:30 am", "10 am"]}  # fmt: skip


def argument(rng: random.Random, tool: str, name: str, schema: dict[str, Any]) -> Any:
    kinds = {k.get("type") for k in schema.get("anyOf", [schema])}
    if "boolean" in kinds:
        return rng.random() < 0.5
    if "integer" in kinds:
        return rng.choice(INTEGERS[name])
    words = WORDS.get(f"{tool}.{name}") or WORDS.get(name) or ["Sam", " ", "it's", "wrong", "tall"]
    if "array" in kinds:
        return [rng.choice(words) for _ in range(rng.randint(0, 3))]
    likely = LIKELY.get("time" if words is TIME_WORDS else name)
    if likely and rng.random() < 0.6:
        return rng.choice(likely)
    if rng.random() < 0.5:
        return rng.choice(words)
    return jumble(rng, words, 3)


def order(rng: random.Random) -> dict[str, Any]:
    """An item with the choices that it needs, as a model would pass them."""
    outlet = rng.choice(brain.OUTLETS)
    item = rng.choice(list(hotel.ITEMS[outlet].values()))
    choices = [
        rng.choice([f"{gid}:{c[0]}", c[1], c[0]])
        for gid, g in hotel.groups_of(item)
        if g["pick"] or rng.random() < 0.4
        for c in [rng.choice(g["choices"])]
    ]
    return {
        "outlet": outlet,
        "item": item["name"],
        "choices": choices,
        "quantity": rng.randint(1, 20),
    }


def apt(rng: random.Random, b: Any, tool: str) -> dict[str, Any]:
    """Arguments that fit together, for the tools that random ones hardly get past."""
    if tool == "add_to_order":
        return order(rng)
    if tool in ("remove_from_order", "review_order"):
        filled = [o for o in brain.OUTLETS if b.guest.carts[o]] or ["dining"]
        outlet = rng.choice(filled)
        if tool == "remove_from_order":
            lines = b.guest.carts[outlet] or [hotel.Line("chocolate-cake", 1)]
            item = hotel.ITEMS[outlet][rng.choice(lines).item_id]
            return {"outlet": outlet, "item": rng.choice([item["name"], item["id"]])}
        tip = {"tip_percent": rng.choice([0, 10, 15, 20])} if rng.random() < 0.6 else {}
        to = {"deliver_to": rng.choice(["room", "cabana"])} if rng.random() < 0.6 else {}
        return {"outlet": outlet, **tip, **to, **({"cabana": "4"} if rng.random() < 0.3 else {})}
    if tool == "book_activity":
        a = rng.choice([a for a in hotel.ACTIVITIES.values() if a["times"]])
        day = rng.choice(["tomorrow", "Friday", "2026-11-28"])
        return {
            "activity": a["name"],
            "date": day,
            "time": rng.choice(a["times"]),
            "guests": rng.randint(1, 6),
        }
    if tool == "quote_meeting":
        room = rng.choice(list(hotel.ROOMS.values()))
        layout = rng.choice(list(room["layouts"]))
        return {
            "room": room["name"], "layout": layout, "headcount": rng.randint(1, room["layouts"][layout]),
            "date": rng.choice(hotel.MEETINGS["dates"]), "block": rng.choice(["morning", "afternoon", "full", "hours"]),
            "start": rng.choice(["8 am", "2:30 pm", "17:00"]), "hours": rng.randint(1, 5),
            "catering": rng.sample(WORDS["catering"], 2), "av": rng.sample(WORDS["av"], 2),
        }  # fmt: skip
    return {}


def new_brain(stay: dict[str, Any]) -> Any:
    b = brain.BelmonteBrain(client=AsyncOpenAI(api_key="none"))
    b.guest = brain.Guest.from_init(stay)
    return b


def stay(rng: random.Random) -> dict[str, Any]:
    """What the app may start a call with."""
    maybe = rng.random
    return {
        "scenario": rng.choice(["arrival", "arrival", "departure"]),
        "checked_in": maybe() < 0.6,
        "checked_out": maybe() < 0.05,
        "room": rng.choice([None, "1412", "0304"]),
        "checkin": {
            "confirmed": maybe() < 0.8,
            "idVerified": maybe() < 0.8,
            "arrival": rng.choice([None, "now", "15:00", "16:00", "19:00"]),
            "floor": rng.choice([None, "high", "low", "any"]),
            "bed": rng.choice([None, "king", "queens"]),
            "quiet": rng.choice([None, True, False]),
            "early": rng.choice([None, True, False]),
        },
        "charges": [
            {"id": f"x{i}", "category": rng.choice(["dining", "bar", "spa", "fee"]),
             "label": rng.choice(["In-room dining", "Drinks delivery"]), "amount": rng.randint(1, 99999) / 100}
            for i in range(rng.randint(0, 3))
        ],
        "disputes": rng.choice([[], ["x0"], ["x1", "spa-1123"]]),
        "late": rng.choice([None, None, "13:00"]),
        "visitors": {"v-chen": rng.choice(["pending", "approved", "declined"])},
    }  # fmt: skip


#: The minutes at which a menu, the alcohol, the cabanas or the spa changes, and beside them.
HOURS = ["00:00", "01:59", "02:00", "05:59", "06:00", "06:29", "06:30", "10:59", "11:00",
         "11:30", "11:31", "15:50", "15:59", "16:00", "17:59", "18:00", "21:59", "22:00", "23:59"]  # fmt: skip


def night(n: int) -> list[Row]:
    """Calls at other times of the day: ``now`` in the stay is for the test, not the app's."""
    rows: list[Row] = []
    scenario = hotel.SCENARIOS["arrival"]
    before = scenario["now"]
    # Those that ask what time it is.
    menus = {"show_menu", "add_to_order"}
    others = {"set_room_preferences", "set_early_check_in", "spa_times", "choose_spa_time",
              "book_activity", "front_desk_request"}  # fmt: skip
    carts = {"dining": [{"item_id": "latte"}], "bar": [{"item_id": "bay-mule", "qty": 3}]}
    known = {"scenario": "arrival", "checked_out": False, "carts": carts}
    for i, now in enumerate(HOURS * max(1, n // 1600)):
        scenario["now"] = now
        try:
            for tools in (menus, {"review_order"}, others):
                rows += calls(random.Random(i), 8, tools, now=now, **known)
        finally:
            scenario["now"] = before
    return rows


def calls(rng: random.Random, n: int, only: set[str] | None = None, **known: Any) -> list[Row]:
    """``n`` tools, eight to a call: ``only`` some of them, of a stay with ``known`` in it."""
    rows: list[Row] = []
    for _ in range(max(1, n // 8)):
        at = stay(rng) | known
        b = new_brain(at)
        moves: list[Row] = []
        b._send = lambda move, args, moves=moves: moves.append([move, args])
        steps: list[Row] = []
        for _ in range(8):
            method = rng.choice([t for t in b.tools if not only or t.__name__ in only])
            name = method.__name__
            types = [t for t in method.__func__.__annotations__ if t != "return"]
            asked: dict[str, Any] = {}
            args: list[BaseModel] = []
            if types:
                model = getattr(brain, method.__func__.__annotations__[types[0]])
                schema = model.model_json_schema()
                for field, of in schema["properties"].items():
                    if field in schema.get("required", []) or rng.random() < 0.6:
                        asked[field] = argument(rng, name, field, of)
                if rng.random() < 0.7:
                    asked = apt(rng, b, name) or asked
                args = [model(**asked)]
            turn = brain._Turn()
            token = brain._TURN.set(turn)
            moves.clear()
            try:
                result = asyncio.run(method(*args))
            except Exception as e:
                raised[f"{name}: {type(e).__name__}"] += 1
                break  # the stay may be half changed
            finally:
                brain._TURN.reset(token)
            lines = [turn.must, turn.then, list(turn.cover)]
            steps.append([name, asked, result, list(moves), lines, b.state_line()])
        rows.append([at, steps])
    return rows


# ─── The file ────────────────────────────────────────────────────────────────


def main() -> None:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("--check", action="store_true", help="fail if the file would change")
    parser.add_argument("--random", type=int, default=800)
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument("--out", type=Path, default=HERE / "phrases.json")
    args = parser.parse_args()
    rng, n = random.Random(args.seed), args.random
    tables = {
        "times": times(rng, n),
        "dates": dates(rng, n),
        "texts": texts(rng, n),
        "speakers": speakers(rng, n),
        "amounts": amounts(rng, n),
        "clocks": clocks(),
        "days": days(),
        "slots": slots(),
        "rooms": rooms(),
        "calls": calls(rng, n),
        "night": night(n),
    }
    for error, count in sorted(raised.items()):
        print(f"left out, {error}: {count}", file=sys.stderr)
    dump = [
        f'"{name}": [\n' + ",\n".join(json.dumps(r, ensure_ascii=False) for r in rows) + "\n]"
        for name, rows in tables.items()
    ]
    text = "{\n" + ",\n".join(dump) + "\n}\n"
    if args.check:
        if not args.out.is_file() or args.out.read_text(encoding="utf-8") != text:
            sys.exit(f"{args.out} is not what the Python modules answer now")
        return
    args.out.write_text(text, encoding="utf-8")


if __name__ == "__main__":
    main()
