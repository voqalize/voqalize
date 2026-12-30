"""What the sugar brain is asked, for ``python.json`` (see demos/bin/pytable.py).

No call here is one that Python refuses. The Go brain answers those with a result and not an
error, so that the SDK does not log what the patient said: ``private`` in tools.go, and its
tests in brain_test.go."""

from __future__ import annotations

import json
import random
from collections.abc import Coroutine
from types import SimpleNamespace
from typing import Any

from pytable import ODD, Step, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.sugar import brain
from voqalize_demos.testing import Reply, reply

DAY = {
    "date": "Thursday, 16 July",
    "logged_meals": [
        {
            "meal": "breakfast",
            "time": "8:30 AM",
            "items": ["Poha \u00d7 1 plate"],
            "total_kcal": 250,
        },
        {"meal": "snack", "time": "11 AM", "items": ["Guava \u00d7 1"], "total_kcal": 60.5},
        {"time": "noon"},
    ],
    "logged_activity": ["Walk, 20 min (7:00 AM)"],
    "medications": [
        {"name": "Metformin 500mg", "timing": "morning", "status": "taken"},
        {"name": "METFORMIN 500mg", "timing": "night", "status": "pending"},
        {"name": "Glimepiride", "timing": "night"},
        {"name": "", "status": "pending"},
        {"name": None, "status": "pending"},
        {"timing": "noon", "status": "pending"},
        {"name": 7, "status": "pending"},
        {"name": "İnsulin ΟΔΟΣ", "status": "pending"},
    ],
}
SCENARIO = {
    "talk_mode": "guided",
    "joined_from_nudge": "Evening, Meera.",
    "patient": {"name": " Meera Iyer ", "age": 42, "weight_kg": 71.0},
    "today": DAY,
}
ROTI = {"name": "Roti", "quantity": "2", "calories": 180}
DAL = {"name": "Dal (katori)", "quantity": "1 katori", "calories": "150"}


# What repr() and a format turn on, in what the model writes and the screen then shows.
WORDS = [
    "it's",
    """it's "x\"""",
    "a\\b",
    "two\nlines\t",
    "100% %s {0}",
    "snake_case",
    "\x1f\xa0\u200b",
    "\u095d \u0922\u093c 😀",
    "\u2028<b>&",
]


def event(name: str, **payload: Any) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def read() -> Step:
    """The model reads the screen, which holds the turn, and then speaks."""
    step = tool("read_screen")
    return say("read_screen", *step.replies, reply("I see."))


def meal(kind: str, *items: dict[str, Any], **more: Any) -> Step:
    return tool("log_meal", meal_type=kind, time_label="8 PM", items=list(items), **more)


def dose(name: str, status: str = "taken", **more: Any) -> Step:
    return tool("mark_medication", name=name, status=status, **more)


def both(*names: str) -> Step:
    """Tools called in one response that says nothing."""
    fields: dict[str, dict[str, Any]] = {"switch_language": {"language": "Hindi"}}
    return say(" ".join(names), Reply(calls=tuple((n, fields.get(n, {})) for n in names)))


def moves() -> list[Step]:
    """Every tool that moves the phone, once."""
    return [
        meal("dinner", ROTI, DAL),
        tool("log_activity", kind="Walk", duration_min=15, time_label="now"),
        dose("Metformin 500mg"),
        tool("show_glucose"),
        tool("play_video", video_id="breathing"),
        tool("pause_video"),
        tool("resume_video"),
        tool("set_commitment", text="Walk after dinner"),
        tool("flag_for_care_team", topic="Dose", detail="Asked about the dose."),
        tool("show_sensor_renewal"),
        tool("confirm_sensor_order"),
        *(tool("highlight", section=s) for s in brain.Section.__args__),
        tool("show_summary", lines=["A good day"]),
    ]


CALLS = [
    # Every tool, with what each may leave out, and the screen after it.
    call(
        read(),
        *(step for move in moves() for step in (move, read())),
        meal("breakfast", ROTI, note="again"),
        meal("snack", {"name": "Samosa", "quantity": "½", "calories": 0}),
        meal("lunch", ROTI),
        meal("lunch", DAL, DAL, note="ate out — canteen"),
        meal("other", {"name": "", "quantity": "", "calories": -5}),
        read(),
        tool("log_activity", kind="Yoga", duration_min="30", time_label="", note="slow"),
        dose("metformin 500MG (night)", "skipped", time_label="after dinner"),
        dose("Glim", "missed"),
        read(),
        dose("7"),
        dose("None of them", "missed"),
        dose("i̇nsulin οδος", "missed"),
        dose("İNSULIN ΟΔΟΣ", "skipped"),
        dose("Aspirin"),
        read(),
        dose("", "missed"),
        read(),
        tool("show_glucose", focus_time_label="2:15 PM", note="Rise after lunch"),
        tool("play_video", video_id="", start_sec=90),
        tool("set_commitment", text="Two rotis", when="tomorrow evening"),
        tool("flag_for_care_team", topic="Dizzy", detail=""),
        tool("show_sensor_renewal"),
        tool("show_summary", lines=["One", "", "Three"], flagged="Dizzy"),
        read(),
        idle(1),
        idle(2),
        init={"language": "English", "scenario": SCENARIO},
    ),
    # The same moves in Hindi, whose lines are other ones, and the way there and back.
    call(
        *moves(),
        tool("switch_language", language="English"),
        *moves(),
        tool("switch_language", language="Hindi"),
        tool("pause_video"),
        tool("switch_language", language="Hindi"),
        redial(),
        read(),
        tool("pause_video"),
        init={"language": " Hindi ", "scenario": SCENARIO},
    ),
    # A tap: what is aimed at the screen is refused until the model has read it, and the
    # rest is not. A pause with no video is still sent.
    call(
        event("sensor_order_confirmed"),
        *moves(),
        read(),
        dose("Metformin 500mg"),
        tool("show_sensor_renewal"),
        read(),
        event("video_closed"),
        event("sensor_order_confirmed"),
        say("Done.", reply("Lovely.")),
        tool("pause_video"),
        tool("resume_video"),
        read(),
        tool("confirm_sensor_order"),
        event("video_closed", id="x"),
        event("screen_changed", meals=3),
        message("ui-event", {"event": "video_closed"}),
        tool("highlight", section="plan"),
        message("client-message", {"t": "video_closed", "d": {}}),
        tool("highlight", section="plan"),
        init={"scenario": SCENARIO},
    ),
    # Odd words, numbers that pydantic reads as whole, and sums of them.
    call(
        meal("dinner", *({"name": w, "quantity": w, "calories": 1} for w in WORDS)),
        *(tool("log_activity", kind=w, duration_min=1, time_label=w) for w in WORDS),
        *(
            tool("log_activity", kind="Walk", duration_min=n, time_label="now")
            for n in (0, -1, 2.0, -0.0, "007", " 3 ", "2.0", "1_0", "+4", True, 10**12)
        ),
        *(tool("flag_for_care_team", topic=w, detail=w) for w in WORDS),
        tool("set_commitment", text=WORDS[1], when=WORDS[2]),
        tool("play_video", video_id=WORDS[4], start_sec=-1),
        meal(
            "lunch", *({"name": "x", "quantity": "", "calories": n} for n in (10**12, "7", -8, 2.0))
        ),
        meal("snack", *[ROTI] * 40),
        dose("aspirin"),
        read(),
    ),
    # The line for a silent response is in the language the call was in at its last move.
    call(
        both("show_glucose", "switch_language"),
        both("switch_language"),
        both("switch_language", "pause_video"),
        both("show_glucose", "show_sensor_renewal", "pause_video"),
        event("video_closed"),
        both("confirm_sensor_order"),
        both("show_glucose", "confirm_sensor_order"),
        redial(),
        both("confirm_sensor_order"),
        read(),
    ),
    # What the page may send for the language and the scenario.
    *(
        call(read(), tool("pause_video"), dose("Metformin"), init=init)
        for init in (
            {},
            {"language": "hindi"},
            {"language": None, "scenario": None},
            {"language": ["Hindi"], "scenario": ["a"]},
            {"language": "\x1cHindi\u3000", "scenario": {}},
            {"language": "French", "scenario": {"today": "Thursday", "patient": "Meera"}},
            {
                "scenario": {
                    "today": {"logged_meals": None, "logged_activity": "", "medications": {}}
                }
            },
            {
                "scenario": {
                    "today": {"logged_meals": 0, "logged_activity": False, "medications": 0.0}
                }
            },
        )
    ),
    # Lists that are no lists: shown as they are.
    call(
        read(),
        init={
            "scenario": {
                "today": {
                    "logged_meals": "two rotis",
                    "logged_activity": {"walk": [20, True]},
                    "medications": 3,
                }
            }
        },
    ),
]


def _value(rng: random.Random, depth: int = 0) -> Any:
    kind = rng.randrange(7 if depth < 3 else 5)
    if kind == 0:
        return rng.choice((None, True, False))
    if kind == 1:
        return rng.choice((0, -7, 12345678901234567890, 3))
    if kind == 2:
        return rng.choice((0.1, 71.0, -0.0, 1e16, 1e-7, 123456.789, 5e-324, rng.random()))
    if kind < 5:
        alphabet = 'ab"\\/<>&\n\r\t\b\f\x00\x1f\x7f\x85é\u2028\u2029\ufeffन😀'
        return "".join(rng.choices(alphabet, k=rng.randint(0, 8)))
    if kind == 5:
        return [_value(rng, depth + 1) for _ in range(rng.randint(0, 4))]
    return {str(_value(rng, 3)): _value(rng, depth + 1) for _ in range(rng.randint(0, 4))}


def tables() -> dict[str, Any]:
    rng = random.Random(41)
    values = [_value(rng) for _ in range(400)]
    return {
        "dumps": [
            # As the page sends it, and as Python writes it into the prompt.
            {"sent": json.dumps(v), "written": json.dumps(v, ensure_ascii=False)}
            for v in values
        ]
    }


MEDICINES = [
    "Metformin 500mg",
    "Glimepiride",
    "\u0922\u093c\u093e\u0908 मेटफ़ॉर्मिन",
    "İnsulin ΟΔΟΣ",
    "Straße ß",
    "Vitamin D3",
]


def _run(hook: Coroutine[Any, Any, Any]) -> Any:
    """What a hook that waits for nothing returns: a loop is running already."""
    try:
        hook.send(None)
    except StopIteration as done:
        return done.value
    raise AssertionError("the hook waits")


def _brain(init: dict[str, Any]) -> brain.SugarBrain:
    """The brain as the session's start leaves it."""
    b = brain.SugarBrain(client=None)  # pyright: ignore[reportArgumentType]
    _run(b.on_session_start(SimpleNamespace(init=init)))  # pyright: ignore[reportArgumentType]
    return b


def _day(rng: random.Random, names: list[str]) -> dict[str, Any]:
    """A day a page might send, and now and then one it should not."""
    odd: list[Any] = [None, "Roti", 7, 0, True, [], {}, ["Roti"], {"meal": "lunch"}, 1.5]

    def rows(row: Any) -> Any:
        if rng.random() < 0.12:
            return rng.choice(odd)
        return [rng.choice(odd) if rng.random() < 0.08 else row() for _ in range(rng.randint(0, 4))]

    def meal() -> dict[str, Any]:
        kind = rng.choice([*brain.MealType.__args__, "Lunch", None, 3])
        return {"meal": kind, "total_kcal": rng.choice((60.5, 250, 71.0))}

    def medicine() -> dict[str, Any]:
        out: dict[str, Any] = {"name": rng.choice([*names, None, 7, 1.0, True, "", ["Metformin"]])}
        if rng.random() < 0.2:
            out.pop("name")
        if rng.random() < 0.7:
            out["status"] = rng.choice(("pending", "taken", None))
        return out | {"timing": "night"}

    day = {"logged_meals": rows(meal), "logged_activity": rows(lambda: "Walk")}
    day["medications"] = rows(medicine)
    if rng.random() < 0.2:
        day.pop(rng.choice(list(day)))
    return day


def _moved(rng: random.Random) -> list[Any]:
    """A day, some moves, which of them Python can make, and the screen after them."""
    names = texts(rng, [rng.choice(MEDICINES)], 1)  # one name in all its forms, for some to meet
    names = [n for n in names if n not in ODD] + rng.choices(ODD, k=4)
    sent = json.dumps(_day(rng, names))
    b = _brain({"scenario": {"today": json.loads(sent)}})
    moves: list[Any] = []
    for _ in range(rng.randint(1, 5)):
        action = rng.choice(
            (
                brain.LogMeal(
                    meal_type=rng.choice(brain.MealType.__args__),
                    time_label=rng.choice(("8 PM", "")),
                    items=[brain.MealItem(name="Roti", quantity="2", calories=rng.randint(-9, 99))],
                ),
                brain.LogActivity(kind="Yoga", duration_min=rng.randint(-1, 90), time_label="now"),
                *[
                    brain.MarkMedication(name=rng.choice(names), status=status)
                    for status in ("taken", "missed", "skipped")
                ],
                brain.PauseVideo(),
                brain.ResumeVideo(),
            )
        )
        try:
            b._mirror(action)
            made = True
        except (AttributeError, TypeError):
            made = False
        moves.append([type(action).__name__, action.model_dump(mode="json"), made])
    return [sent, moves, _run(b.read_screen())]


def _opening(init: dict[str, Any]) -> list[Any]:
    b = _brain(init)
    context = b.system_instruction.removeprefix(brain._SYSTEM_INSTRUCTION)
    return [init, b.language_name, context, _run(b.read_screen())]


# As a page may write them: JavaScript has one kind of number, and JSON takes a key twice.
WRITTEN = [
    *("-0", "-0.0", "0.0", "1E5", "1e+2", "1.50", "1e16", "1e15", "123456789012345678", "1e22"),
    *("0.0001", "0.00001", "1e400", "-1e400", "1e-400", "9007199254740993", "9007199254740993.0"),
    *('{"a": 1, "b": 2, "a": {"c": []}}', '{"": {"": [{}]}}', "[ ]", '"\\ud83d\\ude00\\/\\u007f"'),
]


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    scenarios: list[Any] = [None, 0, "", "x", [], ["a"], {}, {"today": None}, {"today": []}]
    scenarios += [{"today": {"logged_meals": v}} for v in (0.0, "", "x", {"a": 1}, [0], True, 1)]
    scenarios += [{"talk_mode": 3, "patient": ["x"], "today": "x", "b": 1, "a": "\u2028"}]
    languages: list[Any] = [None, True, 7, ["Hindi"], {"Hindi": 1}, *texts(rng, brain._LANG, 150)]
    languages += [w for odd in ODD for w in (f"{odd}Hindi", f"Hindi{odd}")]
    return {
        "opening": [_opening({"scenario": s, "language": "Hindi"}) for s in scenarios],
        "language": [[w, _brain({"language": w}).language_name] for w in languages],
        "moved": [_moved(rng) for _ in range(280)],
        "dumps": [[text, json.dumps(json.loads(text), ensure_ascii=False)] for text in WRITTEN],
    }
