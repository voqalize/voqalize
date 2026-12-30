"""What the interview_bot brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import random
from typing import Any

from pytable import call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.interview_bot import brain
from voqalize_demos.testing import Reply

PAGE = {
    "job": {"title": "Backend Engineer", "description": "<p>Python services <b>at scale</b>.</p>"},
    "candidate": {"name": "Priya Nair", "resume_text": "Six years on payments infrastructure."},
    "plan": {
        "goal": "Find a senior engineer.",
        "sections": {
            "wrap": {"type": "closing", "title": "Closing"},
            "depth": {"type": "technical", "title": "Technical Depth", "topics": ["Retries"]},
            "design": {"max_allowed_section_time": 15},
            "intro": {"type": "introduction", "title": "Introduction"},
        },
    },
}
ADVANCE = "advance_to_next_section"
COMPLETE = "mark_interview_completed"

CALLS = [
    call(
        tool(ADVANCE, section_notes="Six years, payments."),
        message("ui-event", {"event": "section_opened", "payload": {"index": 1}}),
        idle(1),
        tool(ADVANCE),
        say("Sharding.", Reply("How?")),
        # Two moves in one reply, the second of them past the end.
        say("Done.", Reply(calls=((ADVANCE, {}), (ADVANCE, {"section_notes": ""})))),
        tool(ADVANCE, section_notes=7),
        tool(COMPLETE, score=4),
        tool(COMPLETE, summary="Strong on idempotency."),
        tool(COMPLETE),
        init=PAGE,
    ),
    # Titles the page cannot draw: the interview moves on all the same.
    call(
        *(tool(ADVANCE) for _ in range(6)),
        init={
            "plan": {
                "sections": {
                    "a": {},
                    "b": {"title": 2},
                    "c": {"title": ["C"]},
                    "d": {"title": 0},
                    "e": {"title": True},
                    "f": {"title": 'It\'s "F"'},
                }
            }
        },
    ),
    call(tool(ADVANCE), tool(COMPLETE)),
    call(tool(ADVANCE), init={"plan": {"sections": {"only": {"title": "Only"}}}}),
    # The end of the plan, reached twice, and a new brain that begins it again.
    call(
        tool(ADVANCE, section_notes=None),
        tool(ADVANCE),
        tool(ADVANCE),
        tool(ADVANCE),
        tool(COMPLETE, summary=""),
        tool(COMPLETE, summary=None),
        redial(),
        tool(ADVANCE),
        init={
            "plan": {
                "sections": {
                    "Closing": {"title": "  "},
                    "It's": {"title": "", "type": None},
                    "two": {"title": "<b>Two</b>\n"},
                }
            }
        },
    ),
    call(init={"job": "Engineer", "candidate": ["Priya"], "plan": {"sections": ["a", "b"]}}),
]

# What a page may send for a value, from the plain to what no page should.
VALUES: list[Any] = [
    None, "", "   ", "Plain text", "  <p>Two <b>words</b></p>\n", "<br/>", "1 < 2 and 3 > 2",
    "one\xa0two\u2003three\u200bfour\x1cfive\x85six", "<a\nhref='x'>link</a>", "It's", 'say "hi"',
    0, 7, -3, 0.0, 3.0, 2.5, 1e22, True, False, [], {},
    ["a", "", None, 0, 2.0, "<i>kept</i>", ["b", 1], []],
    [{"name": "N", "title": "T"}, {"title": "T"}, {"text": "X"}, {}, {"name": "", "text": 0, "k": 1}],
    {"name": "<b>Name</b>", "title": "T"}, {"title": "  T  "}, {"text": "not read", "n": None},
    {"name": 0, "title": [1, "<b>"], "z": 1}, {"é": "ü\n\t\\", "deep": {"a": [True, 1e-7]}},
    "y" * 599 + "  tail",
]  # fmt: skip
# Around the limit of 600 characters.
LONG = ["x" * 600, "x" * 601, "y" * 599 + "  tail", " " + "z" * 600 + " ", "é" * 700, "😀 " * 301]
TYPES = [
    "introduction", "INTRODUCTION", "closing", "Closing remarks", "technical", "", None, 3,
    ["closing"], "closİng", "introductİon", "clo\u017fing", "closing introduction",
]  # fmt: skip
KEYS = ["intro", "Introduction", "wrap", "closing_section", "depth", "système", "", "9", "a b"]
FIELDS = ["title", "max_allowed_section_time", "goal", "description", *brain._SECTION_DETAIL_KEYS]


def page(rng: random.Random) -> dict[str, Any]:
    """The init data of one call: most of its fields there, each of any value."""

    def some(fields: list[str], chance: float) -> dict[str, Any]:
        return {f: rng.choice(VALUES) for f in fields if rng.random() < chance}

    def section() -> Any:
        if rng.random() < 0.1:
            return rng.choice(VALUES)
        kind = {"type": rng.choice(TYPES)} if rng.random() < 0.8 else {}
        return kind | some(FIELDS, 0.25)

    keys = rng.sample(KEYS, rng.randrange(len(KEYS)))
    candidate = some(["name"], 0.8)
    if rng.random() < 0.7:
        candidate["resume_text"] = rng.choice(["", " ", " Six years. ", "r" * 4001, "é" * 4000, []])
    return {
        "job": some(["title", "description", "short_description"], 0.6),
        "candidate": candidate,
        "plan": some(["goal"], 0.7) | {"sections": {k: section() for k in keys}},
    }


def prompt(init: dict[str, Any]) -> dict[str, Any]:
    """The prompt as on_session_start builds it, or the error that fails the call."""
    plan = init["plan"]
    try:
        whole = brain._build_system_instruction(
            init["job"], init["candidate"], plan, brain._order_sections(plan["sections"])
        )
    except AttributeError as exc:
        return {"init": init, "error": str(exc)}
    return {"init": init, "prompt": whole.removeprefix(brain._SYSTEM_BASE)}


def tables() -> dict[str, Any]:
    rng = random.Random(41)
    pages = [page(rng) for _ in range(60)]
    not_text = [["Six years"], {"years": 6}, 6, 6.5, True]
    pages += [
        {"job": {}, "candidate": {"resume_text": r}, "plan": {"sections": {}}} for r in not_text
    ]
    return {
        "texts": [{"value": v, "text": brain._as_text(v)} for v in VALUES],
        "cuts": [{"text": t, "cut": brain._truncate(t, brain._FIELD_CHARS)} for t in LONG],
        "prompts": [prompt(init) for init in pages],
    }


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    markup = texts(rng, ["<b>", "a < b", "</p>", "x > y", "<<i>>", "<>", "<a b='>'>"], 900)

    # Spaces of every kind, and letters of two characters, on both sides of the cut.
    fills = [" ", "\n", "\xa0", "\x1f", "\u200b", "\u3000", "é", "e\u0301", "😀", "\u0922\u093c", "x"]  # fmt: skip
    long = [
        [pad, "y" * (limit - before), fill, "z" * after]
        for limit in (brain._FIELD_CHARS, brain._RESUME_CHARS)
        for pad in ("", " ")
        for fill in fills
        for before in (0, 1, 2)
        for after in (0, 1)
    ]
    limits = {600: brain._FIELD_CHARS, 4000: brain._RESUME_CHARS}

    def value(depth: int) -> Any:
        """What a page may send, one inside the other."""
        if depth == 0 or rng.random() < 0.4:
            return rng.choice([*VALUES[:-1], *markup[:200]])
        if rng.random() < 0.5:
            return [value(depth - 1) for _ in range(rng.randrange(4))]
        names = rng.sample(["name", "title", "text", "it's", "k"], rng.randrange(4))
        return {name: value(depth - 1) for name in names}

    values = [*markup, *(value(3) for _ in range(500))]

    marks = texts(rng, ["introduction", "closing"], 300)
    plans: list[dict[str, Any]] = []
    for _ in range(120):
        keys = dict.fromkeys(
            rng.choice([*marks, *KEYS]) for _ in range(rng.choice((1, 2, 4, 8, 20)))
        )
        plans.append(
            {k: rng.choice([{}, {}, {"type": rng.choice([*marks, *TYPES])}, "no"]) for k in keys}
        )
    return {
        "text": [[v, brain._as_text(v)] for v in values],
        "cut": [
            [limit, *_cut("".join(parts), limits[limit])]
            for limit in limits
            for parts in long
            if abs(sum(map(len, parts)) - limit) < 5
        ],
        "order": [[plan, [key for key, _ in brain._order_sections(plan)]] for plan in plans],
    }


def _cut(text: str, limit: int) -> list[str]:
    """The text and what is left of it, without the thousands of y both have."""
    cut = brain._truncate(text, limit)
    return [part.replace("y" * (limit - 10), "Y") for part in (text, cut)]
