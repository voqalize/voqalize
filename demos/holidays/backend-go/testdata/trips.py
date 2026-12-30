"""Records what the Python modules answer, for the Go port's tests to match.

    cd demos && uv run --frozen --python 3.12 python holidays/backend-go/testdata/trips.py

asks the real ``holidays/backend`` (its amounts in speech apart, see phrases.py) and writes
``trips.json`` beside this file, one row a line. ``--check`` only fails if the file would
change. For a larger table that is not committed, with other random questions::

    … trips.py --random 20000 --seed 2 --out /tmp/big.json
    HOLIDAYS_TRIPS=/tmp/big.json go test ./holidays/backend-go/...

``--random`` is how many random questions each table gets. A question that Python raises
for is left out and counted, by the kind of error, in what the script prints.

The table ``calls`` holds whole calls: the trip that the page begins with, and then tools
with random arguments and changes made on the page, one after the other. Of each it keeps
what the tool returned or the note that the model reads, the moves, the line for the next
quiet spell, the brain's own lines for the end of the turn, and the trip after it.
"""

from __future__ import annotations

import argparse
import asyncio
import json
import random
import sys
from collections import Counter
from collections.abc import Callable
from datetime import date, timedelta
from pathlib import Path
from typing import Any

from openai import AsyncOpenAI
from voqalize_demos import discovery

from voqalize.sdk.stage.wire import StageEvent

HERE = Path(__file__).resolve().parent
discovery._load_backend_package("holidays", HERE.parents[1] / "backend")

from voqalize_demos._loaded.holidays import brain, lead  # noqa: E402
from voqalize_demos._loaded.holidays import engine as eng  # noqa: E402

Row = list[Any]
raised: Counter[str] = Counter()
TODAY = date(2026, 12, 8)
STYLES = ["relaxed", "adventure", "honeymoon", "family"]
ODD = ["İ", "ß", "Σ", "é", "٣", "'", '"', "\\", "\n", "", "\u200d", "the", "&"]  # fmt: skip


def ask(name: str, f: Callable[[], Any]) -> list[Any]:
    """``[answer]``, or nothing when Python raises."""
    try:
        return [f()]
    except Exception as e:
        raised[f"{name}: {type(e).__name__}"] += 1
        return []


# ─── Words, dates, a trip ────────────────────────────────────────────────────


def said(rng: random.Random, name: str) -> str:
    """A name as it may be heard: whole, in part, in other letters, in a sentence."""
    words = name.split()
    way = rng.random()
    if way < 0.45:
        return name
    if way < 0.6:
        return " ".join(words[: rng.randint(1, len(words))])
    if way < 0.7:
        return " ".join(words[rng.randrange(len(words)) :])
    if way < 0.8:
        return rng.choice([name.lower(), name.upper(), name.replace(" ", "-"), f" {name}  "])
    if way < 0.92:
        return rng.choice(["the {}", "{} please", "from {}", "{}, then", "a {} or so"]).format(name)
    words.insert(rng.randrange(len(words) + 1), rng.choice(ODD))
    return " ".join(words)


def origin(rng: random.Random) -> str:
    known = [*eng.ORIGINS, *eng.ORIGINS.values(), *brain._ALIASES, "Lucknow", "", "del", "Bom bay"]
    return said(rng, rng.choice(known) or "?")


def place(rng: random.Random) -> str:
    known = [d["name"] for d in eng.DESTINATIONS.values()] + [
        c["name"] for c in eng.CITIES.values()
    ]
    known += [*eng.DESTINATIONS, "Thai", "Phi Phi", "Swiss", "UAE", "Indonesia", "Male", "Paris"]
    return said(rng, rng.choice(known))


def month(rng: random.Random) -> str:
    name = rng.choice([*brain._MONTHS, "smarch", "", "ma", "j"])
    return rng.choice(
        [
            name,
            name[: rng.randint(0, 5)],
            f"{name} {rng.randint(2024, 2032)}",
            f"{rng.choice(['late', 'in', 'next', '2027'])} {name}",
            f"{rng.randint(0, 2030):04}-{rng.randint(0, 14):02}",
            f"{rng.randint(2026, 2029)} {rng.randint(0, 99)}",
            str(rng.randint(0, 14)),
            f"{name.upper()} {rng.randint(0, 99999)}",
        ]
    )


def day(rng: random.Random) -> str:
    """A date in one of the forms that ``date.fromisoformat`` takes, and nearly."""
    d = date(rng.choice([1, 1999, 2026, 2027, 2027, 2028, 9999]), 1, 1) + timedelta(
        rng.randint(0, 364)
    )
    year, week, weekday = d.isocalendar()
    text = rng.choice(
        [
            d.isoformat(),
            d.isoformat(),
            d.strftime("%Y%m%d").zfill(8),
            d.strftime("%Y%m%d").zfill(8) + rng.choice(["00", "xx", "-1", "é"]),
            f"{year:04}-W{week:02}",
            f"{year:04}W{week:02}",
            f"{year:04}-W{week:02}-{weekday}",
            f"{year:04}W{week:02}{weekday}",
            f"{year:04}-W{rng.randint(0, 60):02}-{rng.randint(0, 9)}",
            f"{year:04}-{rng.randint(0, 14):02}-{rng.randint(0, 33):02}",
        ]
    )
    if rng.random() < 0.35:
        at = rng.randrange(len(text))
        cut = rng.randint(0, 1)
        text = (
            text[:at] + rng.choice(["-", "W", "0", "5", " ", "+", "٣", "", "x"]) + text[at + cut :]
        )
    return text


def trip(rng: random.Random) -> dict[str, Any]:
    """A trip that the page may send, now and then with something in it that is not right."""
    d = rng.choice(list(eng.DESTINATIONS.values()))
    lo, hi = d["nights"]
    nights = rng.randint(lo, hi)
    split = list(eng.default_split(d, nights))
    if rng.random() < 0.3:
        rng.shuffle(split)
    cities = [c for c, n in zip(d["cities"], split, strict=True) if n]
    out: dict[str, Any] = {
        "from_city": rng.choice(list(eng.ORIGINS)),
        "destination": d["id"],
        "start_date": (TODAY + timedelta(rng.randint(8, 400))).isoformat(),
        "nights": nights,
        "adults": rng.choice([1, 2, 2, 2, 3, 4, 5, 9]),
        "kids": rng.choice([[], [], [], [6], [1], [0, 4], [11, 8, 3]]),
        "budget": rng.choice([0, 0, 90_000, 250_000, 1_000_000]),
        "style": rng.choice([None, None, *STYLES]),
        "split": split,
    }
    flights = [
        f["id"]
        for f in eng.FLIGHTS.values()
        if f["origin"] == out["from_city"] and f["destination"] == d["id"]
    ]
    if rng.random() < 0.7:
        out["flight_id"] = rng.choice(flights)
        out["hotels"] = {}
        for c in cities:
            if rng.random() < 0.7:
                h = rng.choice(c["hotels"])
                out["hotels"][c["id"]] = {
                    "hotel_id": h["id"],
                    "room_id": rng.choice(h["rooms"])["id"],
                }
        out["activities"] = [
            {"day": rng.randint(1, nights + 1), "activity_id": rng.choice(rng.choice(cities)["activities"])["id"]}
            for _ in range(rng.choice([0, 0, 1, 3, 9]))
        ]  # fmt: skip
    if rng.random() < 0.25:
        out[rng.choice(list(out))] = rng.choice(
            [
                None,
                0,
                7,
                -1,
                2.0,
                "x",
                "",
                [],
                [1, "x", 40],
                {},
                {"ubud": 3},
                "2027-02-12",
                "20270301",
            ]
        )
    if rng.random() < 0.15:
        del out[rng.choice(list(out))]
    return out


def new_brain(at: dict[str, Any]) -> Any:
    b = brain.HolidaysBrain(client=AsyncOpenAI(api_key="none"), today=TODAY)
    b.trip = eng.Trip.from_json(at)
    return b


def view(b: Any, at: dict[str, Any]) -> Row:
    """A trip, and all that is worked out from it."""
    t = b.trip
    built = eng.build_package(t) if not t.missing() else t
    return [
        at,
        b.state_line(),
        b.describe(t),
        b.next_note(),
        b.ahead(),
        [b.ahead(c) for c, _ in eng.stops(t)],
        lead.brief_line(t, "en"),
        lead.offer(t, "en"),
        b.describe(built),
    ]


# ─── Whole calls ─────────────────────────────────────────────────────────────


def one_of(rng: random.Random, t: Any, things: str) -> str:
    """The name of a city, hotel or activity, of the trip's own destination as a rule."""
    here = [c for c in eng.CITIES.values() if c["destination"] == t.destination]
    cities = here if here and rng.random() < 0.93 else list(eng.CITIES.values())
    city = rng.choice(cities)
    return said(rng, (city if things == "cities" else rng.choice(city[things]))["name"])


def arguments(rng: random.Random, name: str, b: Any) -> dict[str, Any]:
    """What a model may pass to a tool, with only some of what may be left out."""
    t = b.trip
    maybe: dict[str, Any] = {}
    match name:
        case "list_destinations":
            maybe = {
                "style": rng.choice(STYLES),
                "month": month(rng),
                "domestic": rng.random() < 0.5,
            }
        case "set_trip":
            maybe = {
                "from_city": origin(rng),
                "destination": place(rng),
                "start_date": rng.choice(
                    [day(rng), f"2027-{rng.randint(1, 12):02}-{rng.randint(1, 28):02}"]
                ),
                "month": month(rng),
                "nights": rng.choice([0, 3, 4, 5, 6, 7, 8, 9, 12]),
                "adults": rng.randint(0, 6),
                "kids_ages": rng.choice([[], [5], [0, 11], [12], [13, 4], [1, 2, 3, 4, 5, 6, 7]]),
                "budget": rng.choice([0, 15, 4999, 5000, 150_000, 400_000, 10_000_000, 10_000_001]),
                "budget_per_person": rng.random() < 0.3,
                "style": rng.choice(STYLES),
            }
            return {k: v for k, v in maybe.items() if rng.random() < 0.25}
        case "show_flights":
            maybe = {"sort": rng.choice(["recommended", "price", "duration", "departure"])}
        case "choose_flight":
            airline = rng.choice([f["airline_name"] for f in eng.FLIGHTS.values()])
            words = [
                "the first",
                "second",
                "the second one",
                "three",
                "flight 2",
                "9",
                "0",
                "cheapest",
                "Non-Stop",
            ]
            words += [
                "direct one",
                "the nonstop",
                "number 1 or 2",
                said(rng, airline),
                said(rng, airline),
                "x",
            ]
            return {"choice": rng.choice([*words, rng.choice(list(eng.FLIGHTS))])}
        case "show_hotels":
            wants = [
                "beach",
                "a pool",
                "luxury",
                "5-star",
                "budget",
                "cheaper",
                "family",
                "honeymoon",
                "relaxing",
            ]
            wants += ["adventurous", "cultural", "quiet", " ", "The BEACH", "five star pool"]
            maybe = {"want": rng.choice(wants)}
        case "choose_hotel":
            rooms = [r["name"] for h in eng.HOTELS.values() for r in h["rooms"]]
            maybe = {"room": said(rng, rng.choice(rooms))}
            if rng.random() < 0.6:
                h = rng.choice([h for c in eng.CITIES.values() if c["destination"] == t.destination or not t.destination
                                for h in c["hotels"]])  # fmt: skip
                return {"hotel": h["name"], "room": said(rng, rng.choice(h["rooms"])["name"])}
        case "set_nights":
            pass
        case "suggest_activities":
            maybe = {"day": rng.randint(0, 10), "city": one_of(rng, t, "cities")}
        case "add_activity":
            maybe = {"day": rng.randint(0, 10)}
        case "remove_activity":
            maybe = {"day": rng.randint(1, 8)}
            if t.activities and rng.random() < 0.8:
                on, a = rng.choice(t.activities)
                maybe = {"day": on}
                own = {"activity": said(rng, eng.ACTIVITIES[a]["name"])}
                return own | {k: v for k, v in maybe.items() if rng.random() < 0.3}
    out = {k: v for k, v in maybe.items() if rng.random() < 0.5}
    match name:
        case "show_hotels":
            out["city"] = one_of(rng, t, "cities")
        case "set_nights":
            out |= {"city": one_of(rng, t, "cities"), "nights": rng.randint(-1, 9)}
        case "choose_hotel":
            out["hotel"] = one_of(rng, t, "hotels")
        case "add_activity" | "remove_activity":
            out["activity"] = one_of(rng, t, "activities")
    return out


def by_hand(rng: random.Random, t: Any) -> tuple[str, dict[str, Any]]:
    """A change that the page reports."""
    name = rng.choice(
        ["brief_changed", "brief_changed", "flight_picked", "hotel_picked", "hotel_picked", "nights_changed",
         "activity_added", "activity_removed", "step_changed", "page_changed", "paid"]
    )  # fmt: skip
    here = [c for c in eng.CITIES.values() if c["destination"] == t.destination]
    city = rng.choice(here or list(eng.CITIES.values()))
    data: dict[str, Any] = {"label": rng.choice(["that", "This One", ""])}
    match name:
        case "brief_changed":
            field = rng.choice(
                [
                    "from_city",
                    "destination",
                    "start_date",
                    "nights",
                    "adults",
                    "kids",
                    "budget",
                    "style",
                    "x",
                ]
            )
            values = {
                "from_city": rng.choice([*eng.ORIGINS, "XXX"]),
                "destination": rng.choice([*eng.DESTINATIONS, "Bali"]),
                "start_date": rng.choice(
                    [day(rng), f"2027-0{rng.randint(1, 9)}-1{rng.randint(0, 9)}"]
                ),
                "nights": str(rng.randint(3, 9)),
                "adults": str(rng.randint(1, 9)),
                "kids": rng.choice(["", "6", "6, 1", "x,3", "11,,2"]),
                "budget": rng.choice(["0", "200000", "-5", "٣٠٠٠٠٠", "1e5"]),
                "style": rng.choice([*STYLES, "grumpy"]),
            }
            data |= {"field": field, "value": values.get(field, "1")}
        case "flight_picked":
            data["flight_id"] = rng.choice([*eng.FLIGHTS, "x"])
        case "hotel_picked":
            h = rng.choice(city["hotels"])
            data |= {
                "city": rng.choice([city["id"]] * 5 + ["goa"]),
                "hotel_id": h["id"],
                "room_id": rng.choice(h["rooms"])["id"],
            }
        case "nights_changed":
            split = list(t.split)
            rng.shuffle(split)
            data["split"] = rng.choice([split, split, [str(n) for n in split], [1, "x"], None])
        case "activity_added" | "activity_removed":
            data |= {"activity_id": rng.choice(city["activities"])["id"], "day": rng.randint(1, 6)}
            if t.activities and rng.random() < 0.6:
                on, a = rng.choice(t.activities)
                data |= {"activity_id": a, "day": on}
        case "step_changed":
            data["step"] = "days"
        case "page_changed":
            data["page"] = rng.choice(["home", "plan", ""])
        case _:
            data["reference"] = rng.choice(["WL-1é", ""])
    return f"trip.{name}", data


def in_order(b: Any, before: list[tuple[int, str]], result: str) -> str:
    """set_nights names what it dropped in the order of a set, another one in each run; Go
    names it in the trip's. This writes Python's answer in that order."""
    kept = {a for _, a in b.trip.activities}
    dropped = [
        eng.ACTIVITIES[a]["name"] for a in dict.fromkeys(a for _, a in before) if a not in kept
    ]
    head, mark, tail = result.partition(" Dropped because their day moved: ")
    if not mark:
        return result
    return head + mark + ", ".join(dropped) + tail[len(", ".join(dropped)) :]


def calls(rng: random.Random, n: int) -> list[Row]:
    """``n`` steps, ten to a call."""
    rows: list[Row] = []
    while sum(len(steps) for _, steps in rows) < n:
        at = trip(rng) if rng.random() < 0.85 else {}
        if not (made := ask("from_json", lambda at=at: new_brain(at))):
            continue
        b = made[0]
        moves: list[Row] = []
        soon: list[str] = []
        b._send = lambda move, args, moves=moves: moves.append([move, args])
        b._say_soon = soon.append
        steps: list[Row] = []
        for _ in range(10):
            before = list(b.trip.activities)
            record = brain._Owed()
            token = brain._OWED.set(record)
            if rng.random() < 0.3:
                name, sent = by_hand(rng, b.trip)
                who = rng.choice(["visitor", "visitor", "visitor", "agent"])
                event = StageEvent(name=name, by=who, data=sent)
                answer = ask(name, lambda b=b, event=event: b._visitor_did(event) or "")
                question = ["page", name, who, sent]
            else:
                method = rng.choice(b.tools)
                name = method.__name__
                sent = arguments(rng, name, b)
                types = [v for k, v in method.__func__.__annotations__.items() if k != "return"]
                args = [getattr(brain, types[0])(**sent)] if types else []
                answer = ask(
                    name, lambda method=method, args=args: LOOP.run_until_complete(method(*args))
                )
                question = ["tool", name, "", sent]
            brain._OWED.reset(token)
            if not answer:
                break  # what a step that raised leaves behind is not compared
            result = in_order(b, before, answer[0]) if name == "set_nights" else answer[0]
            kind = (
                0
                if record.line is None
                else 3
                if record.always
                else 1
                if record.then is None
                else 2
            )
            debt = [kind, record.line or "", record.then or "", list(record.cover)]
            steps.append([*question, result, list(moves), list(soon), debt, b.state_line(), b.page])
            moves.clear()
            soon.clear()
        rows.append([at, steps])
    return rows


# ─── The other tables ────────────────────────────────────────────────────────


def departures(rng: random.Random, n: int) -> list[Row]:
    rows = []
    for _ in range(n):
        text, today = month(rng), TODAY + timedelta(rng.randint(0, 366))
        rows += [
            [text, today.isoformat(), str(found or "")]
            for found in ask(
                "resolve_month", lambda text=text, today=today: brain.resolve_month(text, today)
            )
        ]
    return rows


def floors(rng: random.Random, n: int) -> list[Row]:
    """What the brain says at the end of a turn, of a debt and the model's words."""
    names = [h["name"] for h in eng.HOTELS.values()] + [a["name"] for a in eng.ACTIVITIES.values()]
    names += ["the & x", "The Spa & Pool", "package", "", "-"]
    rows = []
    for _ in range(n):
        cover = tuple(rng.choice(names) for _ in range(rng.randint(0, 4)))
        words = [
            rng.choice(["", " ", "-", "I like it.", "Done!\n", rng.choice(names)])
            for _ in range(rng.randint(0, 3))
        ]
        words += [said(rng, name) for name in cover[:1] if name.strip() and rng.random() < 0.6]
        o = brain._Owed(
            starts=rng.randint(0, 2), text=" ".join(words), line=rng.choice([None, "Line.", "Line."]),
            at=rng.randint(0, 2), then=rng.choice([None, "", "Next."]), cover=cover, always=rng.random() < 0.1,
        )  # fmt: skip
        kind = 0 if o.line is None else 3 if o.always else 1 if o.then is None else 2
        rows.append(
            [o.starts, o.text, [kind, o.line or "", o.then or "", list(cover)], o.at, o.floor()]
        )
    return rows


def tables(rng: random.Random, n: int) -> dict[str, list[Row]]:
    trips: list[Row] = []
    while len(trips) < n // 8:
        at = trip(rng)
        trips += ask("trip", lambda at=at: view(new_brain(at), at))
    days = [day(rng) for _ in range(2 * n)]
    return {
        "origins": [[s, brain.resolve_origin(s)] for s in (origin(rng) for _ in range(n))],
        "destinations": [[s, brain.resolve_destination(s)] for s in (place(rng) for _ in range(n))],
        "departures": departures(rng, n),
        "dates": [[s, str(eng._parse_date(s) or "")] for s in dict.fromkeys(days)],
        "floors": floors(rng, n),
        "trips": trips,
        "calls": calls(rng, n // 2),
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("--check", action="store_true", help="fail if the file would change")
    parser.add_argument("--random", type=int, default=1000)
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument("--out", type=Path, default=HERE / "trips.json")
    args = parser.parse_args()
    made = tables(random.Random(args.seed), args.random)

    def lines(rows: list[Row]) -> str:
        return ",\n".join(json.dumps(r, ensure_ascii=False, separators=(",", ":")) for r in rows)

    text = "{\n" + ",\n".join(f'"{k}": [\n{lines(rows)}\n]' for k, rows in made.items()) + "\n}\n"
    if args.check:
        if not args.out.exists() or args.out.read_text(encoding="utf-8") != text:
            sys.exit(f"{args.out} is out of date: run this without --check")
    else:
        args.out.write_text(text, encoding="utf-8")
    print({k: len(rows) for k, rows in made.items()}, f"{len(text.encode()):,} bytes")
    if raised:
        print("Python raised:", dict(raised))


LOOP = asyncio.new_event_loop()
if __name__ == "__main__":
    main()
    LOOP.close()
