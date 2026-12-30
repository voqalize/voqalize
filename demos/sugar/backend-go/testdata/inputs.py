"""What the sugar brain is asked, for ``python.json`` (see demos/bin/pytable.py).

No call here is one that Python refuses. The Go brain answers those with a result and not an
error, so that the SDK does not log what the patient said: ``private`` in tools.go, and its
tests in brain_test.go."""

from __future__ import annotations

import json
import random
from typing import Any

from pytable import Step, call, idle, message, redial, say, tool
from voqalize_demos._loaded.sugar import brain
from voqalize_demos.testing import reply

DAY = {
    "date": "Thursday, 16 July",
    "logged_meals": [
        {"meal": "breakfast", "time": "8:30 AM", "items": ["Poha × 1 plate"], "total_kcal": 250},
        {"meal": "snack", "time": "11 AM", "items": ["Guava × 1"], "total_kcal": 60.5},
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
            {"scenario": {"today": {"logged_meals": None, "logged_activity": "", "medications": {}}}},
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
    return {
        str(_value(rng, 3)): _value(rng, depth + 1) for _ in range(rng.randint(0, 4))
    }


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
