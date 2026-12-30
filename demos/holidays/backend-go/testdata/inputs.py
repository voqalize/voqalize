"""What the holidays brain is asked, for ``python.json`` (see demos/bin/pytable.py).

Random trips and arguments are in trips.py. Here are whole turns: what is said, shown and
configured, and what the model reads."""

from __future__ import annotations

import random
from datetime import date
from typing import Any

from pytable import MOMENTS, Call, Step, at, call, clock, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.holidays import brain, engine, persona, prompt
from voqalize_demos.testing import Reply

# Now is Tuesday 8 December 2026.
BRIEF: dict[str, Any] = {
    "from_city": "DEL",
    "destination": "bali",
    "start_date": "2027-02-12",
    "nights": 6,
    "adults": 2,
    "kids": [],
    "budget": 0,
    "style": "honeymoon",
    "split": [3, 3],
}
PLAN: dict[str, Any] = {"page": "plan", "lang": "en", "trip": BRIEF}
FLOWN: dict[str, Any] = {"trip": BRIEF | {"flight_id": "DEL-bali-1"}}
STAYS: dict[str, Any] = {
    "ubud": {"hotel_id": "sayan-ridge", "room_id": "pool-villa"},
    "seminyak": {"hotel_id": "seminyak-shore", "room_id": "ocean"},
}


def event(name: str, payload: dict[str, Any]) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def by_hand(name: str, by: str | None = "visitor", /, **data: Any) -> Step:
    """The page reports a change of the trip."""
    who = {"by": by} if by else {}
    return event("stage_event", {"name": f"trip.{name}", **who, "data": data})


def answered(ref: int, outcome: str = "applied", **more: Any) -> Step:
    """The page says what became of the brain's ref-th move."""
    return event("stage_result", {"call_ref": f"c{ref}", "move": "any", "outcome": outcome, **more})


def pick(text: str, name: str, /, **fields: Any) -> Step:
    """The model says ``text`` and calls a tool in one reply."""
    return say("That one.", Reply(text, calls=((name, fields),)))


def read(text: str, name: str, /, **fields: Any) -> Step:
    """The model calls a tool, and says ``text`` with its result."""
    return say("Go on.", Reply("Let me look.", calls=((name, fields),)), Reply(text))


def after(turns: int) -> Call:
    """A budget said so many turns before the model sets another by mistake: what the visitor
    said in their last three turns counts, this one with them."""
    since = [say(f"Hm, {n}.") for n in range(turns)]
    wrong = Reply(calls=(("set_trip", {"budget": 2}),))
    return call(say("Two lakh."), *since[1:], *([say("Sure.", wrong)] if turns else []), init=PLAN)


def group(adults: int, *ages: int) -> Step:
    """How many go. Nine is the most, and a child of eleven still one."""
    return tool("set_trip", adults=adults, kids_ages=list(ages))


CALLS: list[Call] = [
    after(1),
    after(2),
    after(3),
    after(4),
    call(
        *(group(n) for n in (0, 1, 8, 9, 10)),
        *(group(n, 4) for n in (0, 7, 8, 9)),
        group(1, *[4] * 8),
        group(1, *[4] * 9),
        *(group(2, age) for age in (-1, 0, 1, 2, 11, 12)),
        init=PLAN,
    ),
    # Midnight in India, and then in UTC, whose day the brain takes. The day of a call is the
    # one it began on.
    *(
        call(
            tool("set_trip", start_date="2026-12-15"),
            tool("set_trip", start_date="2026-12-16"),
            clock("2026-12-09T00:00:00+00:00"),
            tool("set_trip", start_date="2026-12-15"),
            tool("set_trip", month="December"),
            init=PLAN,
            at=moment,
        )
        for moment in ("2026-12-08T18:30:00+00:00", "2026-12-08T23:59:59+00:00")
    ),
    # Every tool, before there is a brief and after it.
    call(
        tool("list_destinations"),
        tool("list_destinations", style="family", month="January", domestic=False),
        tool("list_destinations", style="grumpy"),
        *(tool(name) for name in ("show_flights", "suggest_activities", "build_package")),
        tool("show_hotels", city="Ubud"),
        tool("choose_flight", choice="2"),
        tool("choose_hotel", hotel="Sayan Ridge"),
        tool("set_nights", city="Ubud", nights=2),
        tool("add_activity", activity="Rafting"),
        tool("remove_activity", activity="Rafting"),
        tool("trip_summary"),
        tool("go_to_checkout"),
        tool("set_trip"),
        tool("set_trip", nights=0),
        tool("set_trip", from_city="Lucknow", destination="Paris", start_date="soon", style="x"),
        tool("set_trip", from_city="Bengalou", destination="Ubud", month="2027-02"),
        tool("set_trip", month="late January", adults=2, kids_ages=[4, 12]),
        tool("set_trip", start_date="2026-12-10", nights=40, budget=15),
        say("Around two lakh.", Reply(calls=(("set_trip", {"nights": 6, "budget": 2}),))),
        tool("set_trip", budget=100_000, budget_per_person=True, style="family"),
        tool("trip_summary"),
        tool("go_to_checkout"),
        idle(1),
    ),
    call(
        tool("show_flights"),
        answered(1),
        tool("show_flights", sort="price"),
        answered(2),
        pick("Lovely, that's in.", "choose_flight", choice="2"),
        answered(3),
        answered(4),
        pick(
            "It is in! Next, Seminyak Shore or Petitenget Pool?",
            "choose_hotel",
            hotel="Sayan Ridge",
        ),
        answered(5),
        answered(6),
        tool("choose_hotel", hotel="Seminyak Shore", room="beachfront"),
        answered(7),
        answered(8),
        tool("suggest_activities", day=1),
        tool("suggest_activities"),
        answered(9),
        tool("add_activity", activity="nothing"),
        pick("Done.", "add_activity", activity="Mount Batur sunrise trek"),
        answered(10),
        tool("add_activity", activity="Mount Batur sunrise trek", day=4),
        tool("remove_activity", activity="Mount Batur sunrise trek"),
        answered(11),
        pick("Off it goes.", "remove_activity", activity="Mount Batur sunrise trek"),
        tool("set_nights", city="Ubud", nights=6),
        answered(12),
        tool("trip_summary"),
        tool("build_package"),
        answered(13),
        tool("go_to_checkout"),
        init=PLAN,
    ),
    # What the model says of a read, and what it does not.
    call(
        read("Two of them suit you.", "show_flights"),
        read("", "show_flights", sort="duration"),
        read("₹1.5 to 2 lakh, {show: total} or 5-6%.", "trip_summary"),
        say("Hm.", Reply("{show: day 3} Day three is {step: days} free. {dance: now} {go: plan}")),
        say("Hm.", Reply(chunks=("It is ₹1.2", "5 cr", "ore, {sh", "ow: total} all in."))),
        say("Hm.", Reply("Here I am.")),
        init=PLAN,
    ),
    # Several picks in one reply: the page is told of the first and the last.
    call(
        say(
            "Both of those.",
            Reply(
                "Both are in.",
                calls=(
                    ("choose_hotel", {"hotel": "Sayan Ridge Villas"}),
                    ("choose_hotel", {"hotel": "Seminyak Shore Resort"}),
                ),
            ),
        ),
        answered(1),
        answered(2),
        say(
            "Twice.",
            Reply(calls=(("choose_hotel", {"hotel": "?"}), ("choose_flight", {"choice": "?"}))),
        ),
        say("Again.", Reply(calls=(("show_flights", {}), ("show_flights", {})))),
        init=FLOWN,
    ),
    # Checkout.
    call(
        tool("go_to_checkout"),
        pick("Opening it.", "go_to_checkout"),
        init={"trip": BRIEF | {"flight_id": "DEL-bali-1", "hotels": STAYS}},
    ),
    call(tool("go_to_checkout"), init=FLOWN),
    # What the visitor does on the page.
    call(
        by_hand("flight_picked", flight_id="DEL-bali-2", label="Saffron Air"),
        idle(1),
        idle(2),
        by_hand("flight_picked", flight_id="nope", label="?"),
        by_hand(
            "hotel_picked",
            None,
            city="ubud",
            hotel_id="sayan-ridge",
            room_id="pool-villa",
            label="Sayan Ridge",
        ),
        by_hand(
            "hotel_picked", city="goa", hotel_id="sayan-ridge", room_id="pool-villa", label="?"
        ),
        say("Good."),
        idle(1),
        by_hand(
            "hotel_picked", "agent", city="ubud", hotel_id="terrace-lodge", room_id="x", label="?"
        ),
        by_hand("nights_changed", split=[2, 4], label="Ubud 2"),
        by_hand("nights_changed", split="x", label="x"),
        by_hand("activity_added", activity_id="ubud-rafting", day=2, label="Rafting"),
        by_hand("activity_added", activity_id="ubud-rafting", day="2", label="Rafting"),
        by_hand("activity_removed", activity_id="ubud-rafting", day=2, label="Rafting"),
        by_hand("step_changed", step="days"),
        by_hand("page_changed", page="checkout"),
        by_hand("exploded", why="?"),
        *(
            by_hand("brief_changed", field=field, value=value)
            for field, value in (
                ("from_city", "BOM"),
                ("nights", "5"),
                ("adults", "3"),
                ("kids", "6, 1"),
                ("budget", "200000"),
                ("style", "family"),
                ("start_date", "2027-03-01"),
                ("destination", "goa"),
                ("destination", "goa"),
            )
        ),
        say("Hm."),
        by_hand("paid", reference="WL-482913", total=1),
        idle(1),
        by_hand("paid"),
        idle(1),
        init=PLAN,
    ),
    call(by_hand("brief_changed", field="style", value="family"), say("Hi.")),
    # What the page should not send: a room or a length of stay that there is not.
    call(
        by_hand("brief_changed", field="nights", value="40"),
        say("Forty."),
        by_hand("hotel_picked", city="ubud", hotel_id="sayan-ridge", room_id="?", label="?"),
        say("Is it in?"),
        idle(1),
        by_hand(
            "hotel_picked", city="ubud", hotel_id="sayan-ridge", room_id="pool-villa", label="Villa"
        ),
        say("Now?"),
        init=PLAN,
    ),
    # Moves that did not land.
    call(
        tool("show_flights"),
        answered(
            1, "refused", refused=[{"arg": "sort", "why": "no"}, {"arg": "x", "why": "interrupted"}]
        ),
        tool("show_flights"),
        answered(
            2,
            "refused",
            refused=[
                {"arg": "sort", "why": "none", "options": list("abcdefghij")},
                {"arg": "x", "why": "?"},
            ],
        ),
        tool("show_flights"),
        answered(3, "failed", detail="it broke"),
        tool("show_flights"),
        answered(4, "unknown", moved=True),
        event("stage_progress", {"call_ref": "c4", "move": "any", "phase": "loading", "ms": 9}),
        answered(4, "undone"),
        answered(4, "failed"),
        event("stage_hello", {"runtime": "1", "contract": 1}),
        event("language_chosen", {"language": "hi"}),
        event("language_chosen", {}),
        event("confetti", {}),
        message("client-message", {"t": "x", "d": 1}),
        say("Hm."),
        init=PLAN,
    ),
    # Amounts, both ways.
    call(
        say("One and a half to two lakh.", Reply(calls=(("set_trip", {"budget": 2}),))),
        say("Yes."),
        say("Okay."),
        say("Sure.", Reply(calls=(("set_trip", {"budget": 2}),))),
        say("₹15.", Reply("₹8 to 12 lakh.")),
    ),
    # The first day that a trip may leave on, and the last that it may not.
    call(
        tool("set_trip", start_date="2026-12-14"),
        tool("set_trip", start_date="2026-12-15"),
        tool("set_trip", from_city="Delhi", destination="Munnar", nights=5),
        tool("show_hotels", city="Munnar", want="budget"),
    ),
    # A flight that lands a day later moves the block printing to a Sunday.
    call(
        tool("choose_flight", choice="MAA-rajasthan-2"),
        init={
            "trip": {
                "from_city": "MAA",
                "destination": "rajasthan",
                "start_date": "2027-02-12",
                "nights": 5,
                "activities": [{"day": 2, "activity_id": "jaipur-block-print"}],
            }
        },
    ),
    # The third turn back is the last that a budget is looked for in.
    call(
        say("Two lakh."),
        say("Yes."),
        say("Okay.", Reply(calls=(("set_trip", {"budget": 2}),))),
    ),
    # How a call begins.
    *(
        call(say("Hi."), init=init)
        for init in (
            {"page": "home"},
            {"trip": {"adults": 12, "destination": "goa"}},
            {"page": "home", "lang": " English ", "trip": None},
            {"page": "checkout", "lang": 7, "trip": []},
            {"trip": {"destination": "goa", "nights": 9, "budget": -1, "kids": [40, "x", 3]}},
            {
                "trip": BRIEF
                | {
                    "split": [6, 1],
                    "style": "x",
                    "flight_id": "DEL-goa-1",
                    "hotels": STAYS | {"goa": 1},
                }
            },
        )
    ),
    # A socket that drops. The page's init is as it was when the call began.
    call(
        by_hand("page_changed", page="plan"),
        tool("set_trip", from_city="Pune", destination="goa", month="May", nights=4),
        by_hand("flight_picked", flight_id="PNQ-goa-1", label="?"),
        redial(),
        idle(1),
        answered(1),
        tool("show_hotels", city="North Goa"),
        say("Where was I?", Reply("Goa.")),
        init={"page": "home"},
    ),
]


def tables() -> dict[str, Any]:
    """The prompts for a persona who speaks Hindi as well, which nobody does today."""
    one = dict(persona.LANGUAGES)
    persona.LANGUAGES["hi"] = persona.Speaking("hi", "Hindi", "v", "", "", "")
    try:
        both = [prompt.system_instruction("plan", tag, date(2026, 12, 8)) for tag in ("en", "hi")]
        tags = ", ".join(f"{t} ({s.name})" for t, s in persona.LANGUAGES.items())
    finally:
        persona.LANGUAGES.clear()
        persona.LANGUAGES.update(one)
    return {
        "two_languages": both,
        "tags": tags,
        "set_language": brain.HolidaysBrain.set_language.__doc__,
    }


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    months = ["January", "may 2027", "2027-02", "2026 12", "12", "february 2028", "Dec"]
    said = texts(rng, months, 250)
    today: list[Any] = []
    months_at: list[Any] = []
    for moment in MOMENTS:
        with at(moment):
            now = brain.HolidaysBrain(client=None).today  # type: ignore[arg-type]
        today.append([moment, str(now), str(engine.earliest(now))])
        for text in [*months, *(said if moment == MOMENTS[0] else [])]:
            try:
                start = brain.resolve_month(text, now)
            except ValueError:
                continue  # trips.json has what Python raises for
            months_at.append([str(now), text, start and str(start)])
    return {"today": today, "months": months_at}
