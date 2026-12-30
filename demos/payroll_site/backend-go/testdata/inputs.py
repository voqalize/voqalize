"""What the payroll_site brain is asked, for ``python.json`` and ``edges.json`` (see
demos/bin/pytable.py)."""

from __future__ import annotations

import inspect
import itertools
import random
import re
import time
import typing
from datetime import date, timedelta
from types import SimpleNamespace
from typing import Any

from pytable import (
    MOMENTS,
    Call,
    Step,
    around,
    at,
    call,
    clock,
    idle,
    message,
    redial,
    say,
    texts,
    tool,
)
from voqalize_demos._loaded.payroll_site import brain, calendar_rules, data, lines, pricing
from voqalize_demos._loaded.payroll_site.data import MODULES
from voqalize_demos.testing import Reply

# The brain asks for the day with ``datetime.now().astimezone()``, which reads the machine's
# zone. pytable.py says it is UTC, and this makes Python see that.
time.tzset()

# Now is Tuesday 8 December 2026, 10:30 in India.
SLOT = "2026-12-10-1000-arjun"
OTHER = "2026-12-11-1000-kavya"
TAKEN = "2026-12-09-1030-kavya"
ASHA: dict[str, Any] = {"name": " Asha ", "company": "Inkwell ", "email": "Asha@Inkwell.example"}


def event(name: str, payload: dict[str, Any]) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def changed(name: str, by: str | None = "visitor", /, **data: Any) -> Step:
    """The page reports a change of its state."""
    who = {"by": by} if by else {}
    return event("stage_event", {"name": name, **who, "data": data})


def answered(ref: int, move: str, outcome: str, **more: Any) -> Step:
    """The page says what became of the brain's ref-th move."""
    return event("stage_result", {"call_ref": f"c{ref}", "move": move, "outcome": outcome, **more})


def toggle(language: str) -> Step:
    return event("language_requested", {"language": language})


def hold(slot: str = SLOT, **fields: Any) -> Step:
    return tool("hold_slot", slot_id=slot, **(ASHA | {"email_confirmed": True} | fields))


def lead(text: str, **fields: Any) -> Step:
    """update_lead, after the visitor said ``text``."""
    return say(text, Reply(calls=(("update_lead", fields),)))


def cues(text: str) -> Step:
    return say("Tell me more.", Reply(text))


BOOK: dict[str, Any] = {"page": "/book-demo"}
HINDI: dict[str, Any] = {"lang": "hi"}

CALLS: list[Call] = [
    # The lead card, field by field.
    call(
        tool("update_lead"),
        tool("update_lead", company=" Kestrel ", name="Ravi", headcount=40),
        tool("update_lead", company="Kestrel", name=" Ravi ", headcount=40),
        tool("update_lead", company=" ", name="", headcount=0),
        tool("update_lead", headcount=-3),
        tool("update_lead", states=["karnataka", "Goa", "Goa", "Pradesh", "Tokyo"]),
        tool("update_lead", states=["Goa"]),
        tool("update_lead", states=[], pains=[], current_tool=None),
        tool("update_lead", current_tool="ca_accountant"),
        tool("update_lead", current_tool="ca_accountant"),
        tool("update_lead", current_tool="abacus"),
        tool("update_lead", pains=[" Leave ", "Expense claims", "coffee", "it's cold", "leave"]),
        tool("update_lead", pains=["multi_entity", "integrations"]),
        tool("update_lead", headcount=1000),
        tool("update_lead", headcount=1001),
        tool("update_lead", email="asha at inkwell dot example"),
        tool("update_lead", email="Asha at Inkwell dot example", email_confirmed=True),
        *(
            tool("update_lead", email=email, email_confirmed=True)
            for email in (
                "asha",
                "a b@c.d",
                "a@b@c.d",
                "@c.d",
                "a@.d",
                "a@cd.",
                "a@c..",
                "a@\u2003c.d",
                " a@c.d\n",
                "a@c.d.e",
                "it's",
                "\u0130@c.d",
            )
        ),
        idle(1),
        say("And?", Reply("That is all.")),
    ),
    call(
        lead("We are dedh hazaar people.", headcount=15),
        lead("We are dedh hazaar people.", headcount=1500),
        say("One and a half thousand.", Reply(calls=(("price_plan", {"headcount": 15}),))),
        say("Around do sau.", Reply(calls=(("price_plan", {"headcount": 2}),))),
        say("Yes."),
        say("Okay."),
        say("Fine.", Reply(calls=(("price_plan", {"headcount": 2}),))),
        say("Do hazaar, fir teen hazaar.", Reply("₹8 to 12 lakh, or 8.65 to 9.4%.")),
        say("Go on.", Reply(chunks=("₹1.2", "5 cr", "ore is ", "₹5", "L, 5L."))),
    ),
    # The other tools.
    call(
        tool("mark_modules", ids=[" Payroll ", "leave", "leave", "espresso"]),
        tool("mark_modules", ids=["espresso"]),
        tool("mark_modules", ids=[]),
        *(
            tool("open_page", page=page)
            for page in (
                "/",
                "",
                "pricing",
                "/pricing/?a=b",
                "/tax#slabs",
                "modules/tax",
                "/modules/tax/x",
                "/modules/",
                "/modules/espresso",
                "/careers",
                "/demos/payroll_site/customers//",
                "Pricing",
            )
        ),
        tool("set_language", language="hindi"),
        tool("open_page", page="/tax"),
        tool("set_language", language="hindi"),
        tool("set_language", language="english"),
        tool("set_language", language="french"),
        *(tool("read_screen", slice=s) for s in ("screen", "lead", "pricing", "booking", "cart")),
        tool("confirm_booking", visitor_said_yes=True),
        tool("open_page"),
    ),
    call(
        tool("price_plan", headcount=0),
        tool("price_plan", headcount=12),
        tool("price_plan", headcount=40, filing=True),
        tool("price_plan", headcount=40, modules=["tax", "api", "api", "x", "y"], billing="annual"),
        tool("price_plan", headcount=5000, billing="annual", filing=True),
        tool("price_plan", headcount=5, billing="weekly"),
        changed(
            "pricing.changed",
            None,
            headcount=30,
            modules=["api"],
            billing="annual",
            filing=True,
            plan="Scale",
            monthly=39999,
        ),
        say("Hm."),
        changed("pricing.changed", headcount=30),
        say("Hm."),
        changed("pricing.changed"),
        say("Hm."),
        init={"page": "/pricing"},
    ),
    # The calendar.
    call(
        *(
            tool("demo_slots", day=day, part=part)
            for day, part in (
                (None, "any"),
                ("", "morning"),
                ("tomorrow", "evening"),
                (" Thursday ", "any"),
                ("fri", "afternoon"),
                ("2026-12-14", "evening"),
                ("14 december", "morning"),
                ("December 14", "any"),
                ("saturday", "any"),
                ("2026-12-25", "any"),
                (" ", "any"),
                ("thursday", "evening"),
                ("10 Dec", "any"),
            )
        ),
        tool("demo_slots"),
        tool("demo_slots", day="thu", part="night"),
        hold(name=" "),
        hold(company=""),
        *(
            hold(slot)
            for slot in (
                "first",
                TAKEN,
                "2027-01-04-1000-kavya",
                "2026-12-10-1000-kavya",
                " 2026-12-10-1000-arjun ",
                "2026-12-31-1000-arjun",
                "2026-11-31-1000-arjun",
                "2026-13-01-1000-arjun",
                "a-b-c-d-e",
                "2026-12-10-1000",
                "2026-12-10-1000-arjun-x",
                "2026-12-011-1000-kavya",
                "0-0-0-1000-arjun",
            )
        ),
        hold(email=None),
        hold(email=""),
        hold(email="asha at inkwell"),
        hold(email_confirmed=False),
        hold(headcount=0),
        hold(headcount=-5, topic="migration"),
        hold(OTHER, headcount=120, topic="pricing"),
        tool("confirm_booking", visitor_said_yes=False),
        say("Tell me the topics."),
        hold(topic="lunch"),
        init=BOOK,
    ),
    # Midnight in India, which is 18:30 in UTC, passes during a call: the note's day, what
    # tomorrow is, and a slot that was on the calendar a moment before.
    call(
        tool("demo_slots", day="tomorrow"),
        hold("2026-12-31-1000-arjun"),
        tool("demo_slots", day="thursday", part="morning"),
        *(
            step
            for moment in (
                "2026-12-30T18:29:59+00:00",
                "2026-12-30T18:30:00+00:00",
                "2026-12-31T18:29:59+00:00",
                "2026-12-31T18:30:00+00:00",
                "2027-01-03T18:30:00+00:00",
            )
            for step in (
                clock(moment),
                tool("demo_slots", day="tomorrow"),
                tool("demo_slots", part="evening"),
                hold("2026-12-31-1000-arjun"),
                hold("2027-01-04-1200-arjun"),
            )
        ),
        init=BOOK,
        at="2026-12-29T18:29:59+00:00",
    ),
    # Every answer to "shall I confirm it?", and what the page says to it.
    call(
        hold(),
        say("Yes please."),
        say("Did it work?"),
        answered(6, "booking.confirm", "applied"),
        idle(1),
        idle(2),
        hold(),
        tool("demo_slots", day="thu"),
        hold(OTHER, email_confirmed=False),
        hold(OTHER),
        say("No, wait."),
        hold(OTHER),
        tool("confirm_booking", visitor_said_yes=True),
        say("Sure."),
        init=BOOK,
    ),
    *(
        call(
            hold(),
            say("Go ahead."),
            answered(6, "booking.confirm", outcome, **more),
            idle(1),
            idle(1),
            init=init,
        )
        for init in (BOOK, BOOK | HINDI)
        for outcome, more in (
            ("partial", {"detail": "Booked, invite pending"}),
            ("failed", {}),
            ("applied", {"moved": True}),
            (
                "refused",
                {
                    "refused": [
                        {
                            "arg": "email",
                            "why": "still missing: email",
                            "options": ["name", "email"],
                        },
                        {"arg": "topic", "why": "no topic"},
                    ]
                },
            ),
            ("unknown", {"detail": "the page went away {why}"}),
        )
    ),
    # The model may not say the yes for them, in the reply that holds or in the next.
    call(
        say(
            "Thursday at ten, just book it.",
            Reply(
                calls=(
                    ("hold_slot", {"slot_id": SLOT, **ASHA, "email_confirmed": True}),
                    ("confirm_booking", {"visitor_said_yes": True}),
                )
            ),
            Reply(calls=(("confirm_booking", {"visitor_said_yes": True}),)),
        ),
        init=BOOK,
    ),
    # A yes, a no, both, neither, and the known bug.
    *(
        call(hold(), say(answer), init=BOOK)
        for answer in (
            "Don't book it.",
            "Okay, no.",
            "हाँ जी",
            "नहीं।",
            "ठीक है, कर दो",
            "go,ahead",
            "Nope",
        )
    ),
    # Moves that did not land.
    call(
        tool("open_page", page="/tax"),
        answered(1, "site.go", "applied", moved=True),
        event("stage_progress", {"call_ref": "c1", "move": "site.go", "phase": "loading", "ms": 9}),
        answered(
            1,
            "site.go",
            "refused",
            refused=[{"arg": "path", "why": "no link", "options": ["/a", "/b"]}],
        ),
        answered(1, "site.go", "refused"),
        tool("open_page", page="/tax"),
        answered(2, "site.go", "undone"),
        tool("open_page", page="/tax"),
        answered(3, "site.show", "failed", detail="it did not load"),
        tool("open_page", page="/tax"),
        answered(4, "site.go", "unknown", detail=""),
        answered(5, "site.go", "splendid"),
        cues("{module: Leave tracking} Leave. {module:  Multi Entity } Two. {module: soup} No."),
        cues("{module} One. {show: a | b} Two. {dance: now} And {line: gst} three."),
        cues("{show: plans}"),
        say("Hm."),
    ),
    # What the visitor does on the page.
    call(
        changed("screen.viewed", path="/demos/payroll_site/modules/api/?x#y", title="API"),
        changed("screen.viewed", path="/modules/soup", title="Soup"),
        say("Hm."),
        changed("screen.viewed", None, path="/Pricing", title="?"),
        say("Hm."),
        changed("screen.viewed", "agent", path="/pricing", title="Pricing"),
        say("Hm."),
        changed("screen.viewed", path=None),
        changed(
            "lead.changed",
            company="Kestrel",
            name="Ravi",
            headcount=120,
            states=["Goa"],
            current_tool="in_house",
            pains=["leave"],
            recommended_plan="growth",
            modules=["leave"],
            has_email=True,
            field="pains",
        ),
        say("Hm."),
        tool("update_lead", pains=["statutory"]),
        changed(
            "lead.changed",
            company=None,
            headcount=None,
            states=None,
            pains=None,
            recommended_plan=None,
            modules=None,
            has_email=False,
            field="pains",
        ),
        say("Hm."),
        tool("update_lead", company=" ", name="\u3000"),
        tool("update_lead", company=" ", name=" "),
        changed("lead.changed", "agent", field="name"),
        changed("page.exploded", why="?"),
        event("stage_hello", {"runtime": "1", "contract": 1}),
        event("confetti", {}),
        event("language_requested", {}),
        message("client-message", {"t": "x", "d": 1}),
        say("Hm."),
        *(tool("read_screen", slice=s) for s in ("screen", "lead", "pricing", "booking")),
    ),
    call(
        hold(),
        changed("booking.changed", day="2026-12-10", slot_id=SLOT, filled=["name"], status="ready"),
        changed("booking.confirmed", status="confirmed", slot_id=SLOT, reference="TKD-1"),
        say("Hm."),
        changed("booking.confirmed", status="confirmed", slot_id=OTHER, reference="TKD-2"),
        hold(SLOT),
        changed("booking.changed", "agent", status="x", slot_id=None, reference=None, day=None),
        say("Hm."),
        init=BOOK,
    ),
    call(
        changed("booking.confirmed", None, status="confirmed", slot_id=SLOT, reference="TKD-1"),
        idle(1, Reply("It is booked.")),
        idle(1),
        changed("booking.confirmed", status="confirmed", slot_id=OTHER, reference="TKD-2"),
        idle(1),
        init=BOOK,
    ),
    # Languages.
    call(
        toggle("hi"),
        toggle("Hindi"),
        idle(1),
        toggle("fr"),
        toggle("hi"),
        say("Hello."),
        idle(1),
        tool("update_lead", headcount=12),
        tool("price_plan", headcount=12),
        cues("₹16.8 lakh, ₹1.25 crore, 8.65-9.4%."),
    ),
    call(say("मेरे पास डेढ़ हज़ार लोग हैं", Reply("ठीक है।")), say("English please.")),
    call(
        hold(),
        say("हाँ"),
        answered(6, "booking.confirm", "applied"),
        toggle("en"),
        idle(1),
        init=BOOK,
    ),
    # How a call begins.
    *(
        call(say("Hi."), init=init)
        for init in (
            {},
            HINDI | {"page": "/pricing"},
            {"language": " HINDI ", "page": "/book-demo/"},
            {"lang": "", "language": "hi"},
            {"lang": "fr", "language": "hi", "page": None},
            {"lang": 7, "page": 7},
            {"page": "?x"},
            {"page": "/pricingx"},
            {"page": "/demos/payroll_sitepricing"},
        )
    ),
    # A socket that drops, once in a call. After a second drop the Python brain sends its
    # moves to the socket of the first, and the page gets none; see redial_test.go.
    call(
        changed("screen.viewed", path="/book-demo", title="Book"),
        toggle("hi"),
        redial(),
        idle(1),
        hold(),
        say("Yes."),
        answered(6, "booking.confirm", "applied"),
        idle(1),
    ),
    call(
        tool("update_lead", name="Asha", headcount=40),
        hold(),
        redial(),
        say("Yes."),
        say("What did I say?", Reply("Your name.")),
        init=BOOK,
    ),
    call(
        hold(),
        say("Yes."),
        redial(),
        answered(8, "booking.confirm", "applied"),
        idle(1),
        init=HINDI,
    ),
]


def tables() -> dict[str, Any]:
    first = date(2026, 1, 1)
    days = [first + timedelta(days=i) for i in range(400)]
    headcounts = (-1, 0, 1, 31, 32, 50, 51, 300, 301, 1000, 1001)
    asked = ([], ["tax"], ["declarations", "api"], ["api", "soup", "api"], list(MODULES))
    words = [*lines.YES_WORDS, *lines.NO_WORDS, "book", "it", "maybe", "don't", "don\u2019t"]
    joins = (" ", ", ", "-", "  ", "\n", "\u0301", "\u00bd", "_", "\u0964", "\u200d", "\u00e9")
    return {
        "calendar": [
            f"{d} {[str(x) for x in calendar_rules.business_days(d)]} "
            + " ".join(
                f"{s.id}{'x' if s.taken else ''} {calendar_rules.reference(s)}"
                for s in calendar_rules.slots_on(d)
            )
            for d in days
        ],
        "spoken_days": [
            f"{calendar_rules.day_label(d)} | {calendar_rules.spoken_day(d)} | "
            f"{calendar_rules.spoken_day_hi(d)}"
            for d in days
        ],
        "spoken_times": [
            f"{calendar_rules.spoken_time(t)} | {calendar_rules.spoken_time_hi(t)} | "
            f"{calendar_rules.part_of(t)}"
            for t in (f"{h:02}:{m:02}" for h in range(24) for m in (0, 5, 30))
        ],
        "quotes": [
            pricing.spoken(pricing.quote(n, mods, billing, filing))
            for n, mods, billing, filing in itertools.product(
                headcounts, asked, ("monthly", "annual"), (False, True)
            )
        ],
        "answers": [
            f"{brain._yes_no(text) or '?'} {text}"
            for a, b, join in itertools.product(words, words, joins)
            if len(text := f"{a.title()}{join}{b}") < 60
        ],
        "titles": [
            [path, brain.canonical(path), brain.page_title(brain.canonical(path))]
            for path in (
                "",
                "/",
                "//",
                "?",
                "#",
                "/pricing",
                "/modules",
                "/modules/",
                "/modules/tax",
                "/modules/tax/deep",
                "/modules/soup",
                "/modules//tax",
                "/Tax",
                "/tax/#a?b",
                "/x?a#b",
                "/demos/payroll_site",
                "/demos/payroll_site/",
                "/demos/payroll_site/tax",
                "x/demos/payroll_site",
                "/\u0130",
                "/demos/payroll_site/demos/payroll_site",
            )
        ],
    }


# ─── The edges ───────────────────────────────────────────────────────────────

PARTS = ("morning", "afternoon", "evening", "any")
#: How many random texts each function gets, and calls each tool. More, while looking for a
#: difference; the file is to stay under some 300 KB.
TEXTS, TRIES = 150, 45


def ask(name: str, heard: list[str], card: dict[str, Any], args: dict[str, Any]) -> list[Any]:
    """What one tool answers a call that has heard this and has this on its lead card, with
    the slots that are booked, and the moves it makes."""
    moves: list[Any] = []
    b = brain.PaynoraSiteBrain(client=typing.cast(Any, None))
    b._session = typing.cast(Any, SimpleNamespace(dispatch=moves.append))
    b._heard_recent = heard
    b.lead.update(card)
    b.booked = set(card.get("booked") or [])
    method = getattr(b, name)
    (kind,) = (h for n, h in typing.get_type_hints(method).items() if n != "return")
    waiting = method(kind(**args))
    assert inspect.iscoroutine(waiting)
    try:
        waiting.send(None)
    except StopIteration as done:
        return [name, heard, card, args, done.value, [[m.move, m.args] for m in moves]]
    raise AssertionError(f"{name} waits for something")


def tool_calls(rng: random.Random) -> list[list[Any]]:
    """Each tool with arguments on both sides of what it tells apart."""
    states = texts(rng, data.STATES, TEXTS)
    pains = texts(rng, [*data.PAINS, *(p["label"] for p in data.PAINS.values())], TEXTS)
    modules = texts(rng, MODULES, TEXTS)
    pages = texts(rng, [*data.PAGES, "/modules/tax", "pricing", "/demos/payroll_site/tax"], TEXTS)
    names = texts(rng, ["Asha", "O'Neil", 'Say "hi"', "ढ़ाबा"], TEXTS)
    emails = texts(
        rng, ["asha at inkwell dot example", "a@b.in", "a@b.c", "a@.b.", "a@@b.c"], TEXTS
    )
    heard = [
        "",
        "dedh hazaar",
        "about do sau log",
        "one lakh",
        "डेढ\u093c हज\u093cार",
        "50 thousand 999.5",
    ]
    teams = [
        n for n in around(1, 2, 15, 50, 300, 1000, 1500, 100_000, 10**12) if isinstance(n, int)
    ]
    spelled = "asha dot rao at inkwell dot co dot in"
    cards: list[dict[str, Any]] = [
        {},
        {"company": None, "name": None, "headcount": None, "current_tool": None},
        {"company": "Asha", "name": "Asha", "headcount": 50, "recommended_plan": "starter"},
        {
            "states": ["Goa"],
            "pains": ["leave", "multi_entity"],
            "headcount": 1001,
            "has_email": True,
        },
    ]

    def maybe(value: Any) -> Any:
        return value if rng.random() < 0.6 else None

    def some(items: list[str]) -> list[str]:
        return [rng.choice(items) for _ in range(rng.randint(0, 3))]

    out: list[list[Any]] = []
    for card in cards:
        out += [
            ask("update_lead", [], card, {"company": w, "name": w})
            for w in (" ", "\x1f", "Asha\u3000")
        ]
    out.append(ask("update_lead", [], {}, {"email": spelled, "email_confirmed": True}))
    for card in cards[1:3]:
        out += [ask("update_lead", [], card, {"headcount": n}) for n in teams]
    for day in ("2026-12-10", "monday", "tue", "wed", "18 december", None):
        for part, booked in itertools.product(PARTS, ([], [SLOT, "2026-12-14-1200-arjun"])):
            card = {"booked": booked}
            out.append(ask("demo_slots", [], card, {"day": day, "part": part}))
    for _ in range(TRIES):
        lead = {
            "company": maybe(rng.choice(names)),
            "name": maybe(rng.choice(names)),
            "headcount": maybe(rng.choice(teams)),
            "states": maybe(some(states)),
            "pains": maybe(some(pains)),
            "current_tool": maybe(rng.choice(list(data.TOOLS))),
            "email": maybe(rng.choice(emails)),
            "email_confirmed": rng.random() < 0.7,
        }
        out.append(ask("update_lead", [rng.choice(heard)], rng.choice(cards), lead))
        price = {
            "headcount": rng.choice(teams),
            "modules": some([*MODULES, *modules]),
            "billing": rng.choice(["monthly", "annual"]),
            "filing": rng.random() < 0.5,
        }
        out.append(ask("price_plan", [rng.choice(heard), rng.choice(heard)], {}, price))
        out.append(ask("mark_modules", [], {}, {"ids": some(modules)}))
        out.append(ask("open_page", [], {}, {"page": rng.choice(pages)}))
        form = {
            "slot_id": rng.choice([SLOT, SLOT, OTHER, TAKEN, f"\x1c{SLOT}\u3000"]),
            "name": rng.choice(names),
            "company": rng.choice(names),
            "email": maybe(rng.choice(emails)),
            "email_confirmed": rng.random() < 0.7,
            "headcount": maybe(rng.choice(teams)),
            "topic": rng.choice(list(data.TOPICS)),
        }
        out.append(ask("hold_slot", [], {}, form))
    return out


def halves() -> list[list[Any]]:
    """Every price in which a discount or a tax is half a rupee, and those beside a limit."""
    out: list[list[Any]] = []
    limits = {n for limit in (1, 32, 50, 51, 237, 300, 1000) for n in (limit - 1, limit, limit + 1)}
    for n, mods, billing, filing in itertools.product(
        range(1002), ([], ["declarations"], ["api"]), ("monthly", "annual"), (False, True)
    ):
        q = pricing.quote(n, mods, billing, filing)
        half = (billing == "annual" and q.monthly * 15 % 100 == 50) or any(
            x * 18 % 100 == 50 for x in (q.monthly_net, q.annual_net, q.setup_due)
        )
        if half or n in limits:
            sums = [q.monthly, q.discount, q.monthly_net, q.gst, q.monthly_total, q.setup_gst]
            out.append([n, mods, billing, filing, q.plan, [*sums, q.annual_total]])
    return out


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    out: dict[str, list[Any]] = {"today": [], "days": []}
    said = ["2026-12-10", "10 december", "December 10", "thursday", "Mon", "tomorrow", "1 january"]
    said = [w for w in texts(rng, said, TEXTS) if w]
    for moment in MOMENTS:
        with at(moment):
            now = calendar_rules.today_ist()
            days = calendar_rules.business_days(now)
            out["today"].append([moment, calendar_rules.day_label(now), [str(d) for d in days]])
            who = typing.cast(Any, SimpleNamespace(today=now))
            words = [*("tomorrow", "mon", "Friday"), *(f"{d.day} {d:%B}" for d in days), str(now)]
            for text in [*words, *(said if moment == MOMENTS[1] else [])]:
                found = brain.PaynoraSiteBrain._day(who, text)
                out["days"].append([moment, text, None if found == "closed" else str(found)])

    ids = [SLOT, OTHER, "2028-02-29-1200-arjun", "2027-02-29-1000-arjun", "1969-12-31-1000-kavya"]
    ids += ["2026-12-9-1030-kavya", " 2026 - 12 -+10-1000-arjun", "2_026-1_2-10-1000-arjun"]
    ids += ["२०२६-१२-१०-1000-arjun", "2026-12-10-१०००-arjun", "2026-012-010-1000-arjun"]
    ids += ["-2026-12-10-1000-arjun", "2026-12--10-1000-arjun", "2026-12-1__0-1000-arjun"]
    ids += ["2026-12-_10-1000-arjun", "2026-12-10_-1000-arjun", "2026-00-10-1000-arjun"]
    # Not asked: years of five digits, which no calendar here shows, and the four control
    # characters that str.strip() takes for spaces and int() does not.
    out["slots"] = [
        [text, None if (slot := calendar_rules.parse_slot(text)) is None else slot.id]
        for text in texts(rng, ids, TEXTS)
        if not re.search(r"\d{5}|[\x1c-\x1f]", text)
    ]
    out["prices"] = halves()
    sums = around(1, 999, 1000, 99_999, 100_000, 10**7, 10**12, 2**50)
    out["rupees"] = [[n, data.inr(n)] for n in [*sums, 0.5, 1.5, 2.5, 1000.5, 99_999.5]]
    paths = ["/modules/tax/x", "/modules/api", "/pricing", "/book-demo", "/customers/", "/tax?a#b"]
    paths += ["/demos/payroll_site/tax", "/demos/payroll_site"]
    out["pages"] = [
        [p, c := brain.canonical(p), brain.page_title(c), brain.JOB_NAMES[brain.job_of(c)]]
        for p in texts(rng, paths, TEXTS)
    ]
    tags = [*brain.PERSONA.languages, *brain.PERSONA.language_names.values(), "Hindi", "english"]
    out["tags"] = [[t, brain.PERSONA.tag(t)] for t in texts(rng, tags, TEXTS)]
    names = [*MODULES, *(m["name"] for m in MODULES.values())]
    stage = brain.PaynoraSiteBrain(client=typing.cast(Any, None))
    show = brain.STAGE_MOVES["modules.show"]
    out["cues"] = [
        [t, stage._resolve(show, [t])] for t in [*texts(rng, names, 2 * TEXTS), "multi entity\x1f"]
    ]
    answers = [*lines.YES_WORDS, *lines.NO_WORDS]
    # Python's small İ is an i and a dot of its own, which is no letter: no word goes on over it.
    said = [*texts(rng, answers, 2 * TEXTS), "wa\u0130t", "conf\u0130rm"]
    out["answers"] = [[t, brain._yes_no(t)] for t in said]
    with at(MOMENTS[1]):
        out["tools"] = tool_calls(rng)
    return out
