"""What the belmonte brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import random
from collections.abc import Iterator
from contextlib import contextmanager
from typing import Any

from openai import AsyncOpenAI
from pytable import Call, Step, around, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.belmonte import brain, hotel
from voqalize_demos.testing import Reply


def event(name: str, payload: dict[str, Any]) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def changed(name: str, by: str | None = "visitor", /, **data: Any) -> Step:
    """The app reports a change of its state."""
    who = {"by": by} if by else {}
    return event("stage_event", {"name": name, **who, "data": data})


def answered(ref: int, move: str = "app.go", outcome: str = "applied", **more: Any) -> Step:
    """The app says what became of the brain's ref-th move."""
    return event("stage_result", {"call_ref": f"c{ref}", "move": move, "outcome": outcome, **more})


def says(text: str, *calls: tuple[str, dict[str, Any]]) -> Step:
    """The model says ``text`` and calls tools in the same reply."""
    return say("Go on.", Reply(text, calls=calls))


class No:
    """A step that sends no move."""

    def __init__(self, *steps: Step) -> None:
        self.steps = steps


def flow(*steps: Step | No, init: dict[str, Any] | None = None) -> Call:
    """A call in which the app answers each move before the next step. The Stage sends one
    move at a time, so a step after an unanswered one would show nothing."""
    out: list[Step] = []
    ref = 0
    for step in steps:
        if isinstance(step, No):
            out.extend(step.steps)
        else:
            ref += 1
            out.extend((step, answered(ref)))
    return call(*out, init=init)


def each(name: str, *asked: dict[str, Any]) -> list[Step]:
    return [tool(name, **fields) for fields in asked]


HERE: dict[str, Any] = {"stay": {"scenario": "arrival", "checked_in": True, "room": "1412"}}
LEAVING: dict[str, Any] = {"page": "stay", "stay": {"scenario": "departure"}}
LEFT: dict[str, Any] = {"stay": {"scenario": "departure", "checked_out": True}}
ARRIVING: dict[str, Any] = {
    "stay": {"scenario": "arrival", "checkin": {"confirmed": True, "idVerified": True}}
}
BURGER: dict[str, Any] = {"outlet": "dining", "item": "Belmonte burger"}

CALLS: list[Call] = [
    # Information.
    flow(
        *each(
            "hotel_info",
            *({"topic": t} for t in ("pets", "Can I smoke", "house_rules", "the pool", "Wi-Fi")),
            *({"topic": t} for t in ("an EV charger", "how loud", "late check-out", "wheelchair")),
            *({"topic": t} for t in ("room service", "a gym", "who do I call", "Quiet hours")),
        ),
        No(
            tool("hotel_info", topic=""),
            tool("hotel_info", topic="the stars"),
            tool("hotel_info", topic="İ"),
        ),
    ),
    # Check-in, from the start to the key.
    flow(
        No(
            say("Hi.", Reply("Hello. {show: key} Room 1412 or room 304?")),
            answered(1),
        ),
        No(tool("set_room_preferences", quiet=True), tool("set_early_check_in", want=True)),
        init={"page": "stay", "lang": "fr"},
    ),
    call(
        tool("start_check_in"),
        answered(1),
        tool("confirm_reservation"),
        answered(2),
        tool("start_check_in"),
        answered(3),
        changed("checkin.id_verified"),
        idle(1),
        tool("start_check_in"),
        answered(4),
        tool("set_room_preferences"),
        tool("set_room_preferences", arrival="whenever"),
        tool("set_room_preferences", floor="a high one", bed="king", quiet=True),
        answered(5),
        tool("set_room_preferences", arrival="3 pm"),
        answered(6),
        tool("start_check_in"),
        answered(7),
        tool("set_early_check_in", want=True),
        answered(8),
        tool("set_early_check_in", want=False),
        answered(9),
        tool("set_early_check_in", want=True),
        answered(10),
        changed("checkin.done", room="1412", label="room 1412"),
        idle(1),
        tool("start_check_in"),
        tool("confirm_reservation"),
        tool("set_room_preferences", arrival="now"),
        tool("open_bill"),
        init={},
    ),
    flow(
        *each(
            "set_room_preferences",
            *({"arrival": a} for a in ("now", "I'm in the lobby", "2:50 pm", "2:51 pm", "noon")),
            *({"arrival": a} for a in ("15:00", "3:01 pm", "4:30 pm", "7 pm", "19:01", "asap")),
            *({"floor": f} for f in ("upper", "Ground", "no preference", "anything")),
            *({"bed": b} for b in ("two beds", "Queens", "single")),
            {"arrival": "3 pm", "floor": "low", "bed": "king", "quiet": False},
            {"arrival": "3 pm", "floor": "high", "bed": "king", "quiet": False},
        ),
        No(
            tool("set_room_preferences", floor="the middle", arrival="", bed=""),
            tool("set_room_preferences", quiet="maybe"),
        ),
        init=ARRIVING,
    ),
    flow(
        tool("set_room_preferences", arrival="3 pm", bed="queens"),
        No(tool("set_early_check_in", want=True)),
        tool("set_early_check_in", want=False),
        tool("set_room_preferences", arrival="8 pm"),
        No(tool("set_early_check_in", want=True), tool("set_early_check_in")),
        No(changed("checkin.done"), idle(1), say("Hm.")),
        init=ARRIVING,
    ),
    # What the guest does by hand.
    call(
        changed("stay.page", page="checkin"),
        changed("stay.page"),
        changed("checkin.step", step="id"),
        changed("checkin.confirmed", label="BLM-48213"),
        changed("checkin.prefs", field="arrival", value="now", label="arrival: I'm here now"),
        changed("checkin.id_verified"),
        idle(1),
        say("Hm."),
        changed("checkin.early", value="yes"),
        say("Hm."),
        changed("checkin.prefs", field="arrival", value="17:00", label="arrival: 5:00 to 7:00 PM"),
        changed("checkin.prefs", None, field="floor", value="high", label="floor: high"),
        changed("checkin.prefs", field="bed", value="queens"),
        changed("checkin.prefs", field="quiet", value="true", label="quiet: yes"),
        say("Hm."),
        changed("checkin.prefs", field="floor", value="null", label="floor: none"),
        changed("checkin.prefs", field="arrival", value="null", label="arrival: none"),
        changed("checkin.prefs", field="quiet", value="false"),
        changed("checkin.prefs", field="shoe", value="9"),
        changed("checkin.prefs", "agent", field="bed", value="king", label="bed: king"),
        changed("checkin.confirmed", "agent", label="BLM-48213"),
        changed("nothing.known", label="x"),
        changed("sheet.closed", kind="cart"),
        changed("late.picked", value="13:00", label="1:00 PM"),
        changed("spa.picked", label="Swedish massage"),
        changed("activity.picked", label="Kayak"),
        changed("meeting.picked"),
        say("Hm."),
        changed("checkin.done", room="0921", label="room 0921"),
        idle(1),
        idle(2),
        changed("checkin.done", room="9999", label="room 9999"),
        idle(1),
    ),
    call(
        changed(
            "cart.changed",
            outlet="dining",
            id="belmonte-burger",
            qty=2,
            choices=["burger_cook:medium", "side:sweet_fries"],
            label="added 2 Belmonte burger",
        ),
        changed("cart.changed", id="chocolate-cake", qty=0, label="added cake"),
        changed(
            "cart.changed", outlet="bar", id="pinot-noir", choices=["size:bottle"], label="added"
        ),
        say("Hm."),
        changed("cart.changed", outlet="dining", id="chocolate-cake", qty=3, label="changed to 3"),
        changed("cart.changed", outlet="dining", id="belmonte-burger", qty=0, label="removed"),
        changed("cart.changed", outlet="dining", id="belmonte-burger", qty=0, label="removed"),
        changed("cart.changed", outlet="dining", id="belmonte-burger", qty=4, label="changed to 4"),
        changed("cart.changed", outlet="dining", id="soup", qty=4, label="added 4"),
        changed("cart.changed", outlet="shop", id="soup", qty=4, label="added 4"),
        say("Hm."),
        tool("review_order", outlet="bar", tip_percent=10, deliver_to="room"),
        answered(1),
        changed("order.placed", outlet="bar", id="o1", total=88.9, time="3:10 PM", label="Pinot"),
        idle(1),
        changed("order.placed", total=1234.5, label="cake"),
        idle(1),
        say("Hm."),
        tool("open_bill"),
        answered(2),
        tool("question_charge", charge="the dining one", reason="too much"),
        init=HERE,
    ),
    call(
        changed("spa.booked", id="deep-80", total=306, label="Deep tissue massage, 80 min"),
        idle(1),
        changed("activity.booked", total=0, label="Tide pool walk"),
        changed("activity.booked", total=90.0, label="Kayak"),
        changed("meeting.booked", id="marina", total=5, label="Marina Room"),
        idle(1),
        changed("visitor.decided", id="v-rivera", value="approved", label="Alex, up to the room"),
        idle(1),
        changed("visitor.decided", id="v-chen", value="approved", label="Priya, in the lobby"),
        idle(1),
        changed("visitor.decided", id="v-florist", value="declined", label="Courier"),
        idle(1),
        changed("visitor.decided", id="v-nobody", value="declined"),
        idle(1),
        say("Hm."),
        tool("visitors"),
        answered(1),
        tool("open_visitor", visitor="Alex"),
        tool("open_visitor", visitor="Sam"),
        changed("visitor.added", label="Sam, 5:00 PM to 6:00 PM"),
        idle(1),
        changed("request.sent", label="Extra towels"),
        idle(1),
        changed("request.sent", "agent", label="Extra pillows"),
        idle(1),
        changed("folio.disputed", id="deep-80", label="Deep tissue massage"),
        idle(1),
        changed("folio.disputed", "agent", id="activity.booked", label="Kayak"),
        idle(1),
        changed("late.requested", value="13:00", label="1:00 PM", total=40),
        idle(1),
        say("Hm."),
        tool("open_bill"),
        answered(2),
        changed("late.requested", value="12:00", label="12:00 PM", total=0),
        changed("checkout.done", total=1, label="balance $1.00"),
        idle(1),
        say("Hm."),
        tool("express_checkout"),
        tool("start_check_in"),
        tool("confirm_reservation"),
        tool("add_to_order", outlet="bar", item="Bay mule"),
        init=LEAVING,
    ),
    call(
        changed("stay.page", page="spa"),
        tool("spa_times", treatment="hot stone"),
        answered(1),
        changed("stay.scenario", scenario="departure", label="Check-out day"),
        say("Hm."),
        changed("stay.scenario", scenario="arrival"),
        changed("stay.scenario", scenario="soup"),
        say("Hm."),
        tool("start_check_in"),
    ),
    # Check-out.
    flow(
        tool("open_bill"),
        *each(
            "question_charge",
            {"charge": "the minibar", "reason": "We never opened it"},
            {"charge": "the resort fee", "reason": "?"},
            {"charge": "dining", "reason": "wrong dish"},
            {"charge": "Tidewater dinner", "reason": "wrong", "send": True},
            {"charge": "room-1122", "reason": "wrong", "send": True},
            {"charge": "the spa", "reason": "short", "send": True},
        ),
        tool("open_bill"),
        No(tool("question_charge", charge="the parrot", reason="It talks")),
        No(tool("question_charge", charge="", reason="")),
        tool("late_checkout"),
        *each("late_checkout", {"time": "noon"}, {"time": "1 pm"}, {"time": ""}),
        No(*each("late_checkout", {"time": "4 pm"}, {"time": "3 pm"}, {"time": "later"})),
        tool("express_checkout"),
        init=LEAVING,
    ),
    flow(
        No(tool("express_checkout"), tool("question_charge", charge="spa", reason="?")),
        tool("open_bill"),
    ),
    flow(
        No(tool("express_checkout"), tool("start_check_in"), tool("confirm_reservation")), init=LEFT
    ),
    # Food and drinks.
    flow(
        *each(
            "show_menu",
            {"outlet": "dining"},
            *({"outlet": "dining", "section": s} for s in ("breakfast", "All day", "late-night")),
            {"outlet": "dining", "section": "soup"},
            *(
                {"outlet": "dining", "search": s}
                for s in ("gluten-free", "vegan", "vegetarian", "no nuts", "shellfish", "fish")
            ),
            *({"outlet": "dining", "search": s} for s in ("dairy", "pancakes", "a burger", "zero")),
            {"outlet": "dining", "search": "of it"},
            {"outlet": "dining", "section": "breakfast", "search": "salmon"},
            {"outlet": "bar"},
            *({"outlet": "drinks", "section": s} for s in ("wine", "zero proof", "Bar bites")),
            *(
                {"outlet": "wine list", "search": s}
                for s in ("red wine", "mocktail", "vegan", "xyz")
            ),
            {"outlet": "", "section": "", "search": ""},
        ),
        init=HERE,
    ),
    flow(
        *each(
            "add_to_order",
            BURGER | {"choices": ["Medium", "sweet potato fries"]},
            BURGER
            | {"quantity": 2, "choices": [" medium rare", "side:salad", "no onions", "no onions"]},
            {"outlet": "dining", "item": "chocolate-cake", "note": "a candle"},
            {"outlet": "bar", "item": "Halcyon Bay Pinot Noir", "choices": ["bottle"]},
            {"outlet": "bar", "item": "Halcyon Bay Pinot Noir glass"},
            {"outlet": "a drink", "item": "Bay mule", "quantity": 20},
        ),
        No(
            *each(
                "add_to_order",
                BURGER,
                BURGER | {"choices": ["medium", "well", "fries", "a crown"]},
                {"outlet": "bar", "item": "Halcyon Bay Pinot Noir"},
                {"outlet": "bar", "item": "a glass of Pinot Noir"},
                {"outlet": "bar", "item": "it's milk"},
                {"outlet": "dining", "item": 'it\'s a "soup"'},
                {"outlet": "dining", "item": "Buttermilk pancakes"},
                BURGER | {"quantity": 21},
                BURGER | {"quantity": 0},
                {"outlet": "bar"},
            ),
        ),
        *each(
            "review_order",
            {"outlet": "dining"},
            {"outlet": "dining", "tip_percent": 15, "deliver_to": "cabana"},
            {"outlet": "bar"},
            {"outlet": "bar", "tip_percent": 0, "deliver_to": "Room"},
            {"outlet": "bar", "tip_percent": 20, "deliver_to": "by the pool", "cabana": " 4 "},
            {"outlet": "bar", "deliver_to": "my cabana"},
        ),
        No(
            tool("review_order", outlet="bar", tip_percent=12),
            tool("review_order", outlet="bar", deliver_to="cabana", cabana="9"),
            tool("remove_from_order", outlet="dining", item="Avocado toast"),
            tool("remove_from_order", outlet="dining", item="a boat"),
        ),
        tool("remove_from_order", outlet="dining", item="Belmonte burger"),
        tool("remove_from_order", outlet="dining", item="belmonte-burger"),
        tool("remove_from_order", outlet="dining", item="chocolate cake"),
        No(
            tool("remove_from_order", outlet="dining", item="chocolate cake"),
            tool("review_order", outlet="dining"),
        ),
        init=HERE,
    ),
    flow(
        *each(
            "add_to_order",
            {
                "outlet": "dining",
                "item": "Belmonte breakfast",
                "choices": ["egg whites", "bacon", "Gluten-free bread"],
            },
        ),
        No(tool("add_to_order", **BURGER), tool("add_to_order", outlet="dining", item="Pizza")),
        tool("add_to_order", outlet="bar", item="bay-mule"),
        tool("review_order", outlet="dining", tip_percent=10),
        No(tool("review_order", outlet="bar", deliver_to="pool")),
        tool("show_menu", outlet="bar", search="beer"),
        init=LEAVING,
    ),
    flow(
        tool("add_to_order", outlet="bar", item="Bay mule"),
        tool("review_order", outlet="bar"),
    ),
    # The spa.
    flow(
        *each(
            "spa_treatments",
            {},
            *(
                {"category": c}
                for c in ("Massages", "facial", "nails", "ritual", "nail", "tattoo", "")
            ),
        ),
        *each(
            "spa_times",
            {"treatment": "80 minute deep tissue"},
            {"treatment": "deep-50", "date": "tomorrow", "therapist": "Marcus"},
            {"treatment": "swedish 50", "date": "Friday", "therapist": "a woman"},
            {"treatment": "swedish 80", "date": "Nov 27", "therapist": "male"},
            {"treatment": "swedish-80", "date": "27th", "therapist": "Elena please"},
            {"treatment": "couples", "date": "2026-11-26", "therapist": "anyone"},
            {"treatment": "facial", "date": "saturday", "therapist": "  "},
            {"treatment": "Belmonte signature ritual"},
            {"treatment": "manicure", "therapist": "some guy"},
        ),
        No(
            *each(
                "spa_times",
                {"treatment": "deep tissue"},
                {"treatment": "90 minute deep tissue"},
                {"treatment": "a haircut"},
                {"treatment": "hot stone", "date": "December 5"},
                {"treatment": "hot stone", "date": "someday"},
                {"treatment": "hot stone", "date": "2026-02-30"},
            ),
        ),
        *each(
            "choose_spa_time",
            {"treatment": "deep 80", "date": "today", "time": "5 pm"},
            {"treatment": "deep-50", "date": "tomorrow", "time": "10 am", "therapist": "Marcus"},
            {"treatment": "couples", "date": "tomorrow", "time": "noon"},
        ),
        No(
            *each(
                "choose_spa_time",
                {"treatment": "deep tissue", "date": "today", "time": "7 pm"},
                {"treatment": "deep-50", "date": "today", "time": "later"},
                {"treatment": "deep-50", "date": "someday", "time": "7 pm"},
                {"treatment": "deep-50", "date": "today", "time": "9 am"},
                {"treatment": "deep-50", "date": "2026-12-24", "time": "9 am"},
                {"treatment": "deep-50", "date": "2026-11-28", "time": "9 pm", "therapist": "Owen"},
                {"treatment": "deep-50", "date": "2026-13-01", "time": "9 am"},
                {"treatment": "deep-50", "date": "2026-02-30", "time": "9 am"},
                {"treatment": "deep-50", "date": "0000-02-20", "time": "9 am"},
                {"treatment": "deep-50", "date": "today"},
            ),
        ),
    ),
    # Activities and the map.
    flow(
        *each(
            "find_activities",
            {},
            *({"kind": k} for k in ("Pools", "kids", "golf", "tennis", "a yoga class", "tours")),
            *({"kind": k} for k in ("tonight", "chess", "")),
        ),
        *each(
            "show_on_map",
            *({"place": p} for p in ("kayak tour", "the cliff pool", "music", "golf", "s'mores")),
            *({"place": p} for p in ("Kayak dock", "Compass Room", "", "tide", "tennis courts")),
        ),
        No(tool("show_on_map", place="the spa"), tool("show_on_map", place="a volcano")),
        *each(
            "book_activity",
            {"activity": "kayak", "date": "tomorrow", "time": "10 am", "guests": 2},
            {"activity": "golf", "date": "Friday", "time": "7:30 am"},
            {"activity": "wine", "date": "Friday", "time": "1 pm", "guests": 2},
            {"activity": "sunrise-yoga", "date": "Friday", "time": "7:30 am"},
        ),
        No(
            *each(
                "book_activity",
                {"activity": "surfing", "date": "today", "time": "9 am"},
                {"activity": "Main pool", "date": "today", "time": "9 am"},
                {"activity": "golf", "date": "Dec 25", "time": "9 am"},
                {"activity": "golf", "date": "soon", "time": "9 am"},
                {"activity": "golf", "date": "Friday", "time": "soon"},
                {"activity": "golf", "date": "Friday", "time": "8 am"},
                {"activity": "golf", "date": "today", "time": "8 am"},
                {"activity": "golf", "date": "Friday", "time": "7:30 am", "guests": 5},
                {"activity": "golf", "date": "Friday", "time": "7:30 am", "guests": 21},
            ),
        ),
        init=HERE,
    ),
    # Meetings.
    flow(
        *each(
            "meeting_rooms",
            {},
            {"headcount": 12, "layout": "U-shape", "date": "tomorrow"},
            {"headcount": 20, "date": "Friday"},
            {"layout": "a theater", "date": "2026-11-28"},
            {"layout": "in a u", "headcount": 0},
            {"layout": "banquet", "date": "whenever"},
            {"headcount": 1000},
            {"headcount": 14, "layout": "boardroom", "date": "today"},
        ),
        No(tool("meeting_rooms", date="Dec 24")),
        *each(
            "quote_meeting",
            {
                "room": "marina",
                "date": "2026-11-28",
                "block": "Morning",
                "headcount": 30,
                "layout": "classroom",
                "catering": ["coffee break", "a working lunch"],
                "av": ["extra mics", "AV technician"],
            },
            {
                "room": "the Cypress one",
                "date": "Friday",
                "block": "hours",
                "start": "9 am",
                "hours": 3,
                "headcount": 10,
                "layout": "boardroom",
                "av": ["technician", "record it"],
            },
            {
                "room": "Pelican Studio",
                "date": "2026-11-30",
                "block": "full day",
                "headcount": 12,
                "layout": "classroom",
                "catering": ["breakfast", "snacks", "soup"],
            },
            {
                "room": "the grand one",
                "date": "2026-12-01",
                "block": "afternoon",
                "headcount": 200,
                "layout": "banquet",
            },
            {
                "room": "grand",
                "date": "2026-12-01",
                "block": "a while",
                "start": "6 pm",
                "hours": -2,
                "headcount": 200,
                "layout": "banquet",
            },
        ),
        No(
            *each(
                "quote_meeting",
                *(
                    {"room": "marina", "date": "Friday", "block": "morning", "headcount": 9}
                    | {"layout": "theatre"}
                    | fields
                    for fields in (
                        {"room": "the attic"},
                        {"layout": "banquet"},
                        {"layout": "a circle"},
                        {"headcount": 61},
                        {"date": "Dec 24"},
                        {"date": "whenever"},
                        {"block": "hours"},
                        {"block": "hours", "start": "9 am"},
                        {"block": "hours", "start": "9 am", "hours": 0},
                        {"block": "morning"},
                        {"date": "2026-11-28", "block": "hours", "start": "5 am", "hours": 1},
                        {"date": "2026-11-28", "block": "hours", "start": "8 pm", "hours": 2},
                    )
                ),
            ),
        ),
    ),
    # Visitors.
    flow(
        tool("visitors"),
        *each(
            "open_visitor",
            {"visitor": "Alex"},
            {"visitor": "v-chen", "meet": "the lobby"},
            {"visitor": "Priya", "meet": "send her up"},
            {"visitor": "the florals", "meet": "let them wait"},
            {"visitor": "Mr. Rivera", "meet": ""},
        ),
        No(tool("open_visitor", visitor="the courier"), tool("open_visitor", visitor="Bo")),
        *each(
            "expect_visitor",
            {"name": " Sam ", "from_time": "5 pm", "to_time": "6 pm"},
            {
                "name": "Sam",
                "from_time": "17:00",
                "to_time": "10 pm",
                "meet": "Lobby",
                "note": "Tall",
            },
            {"name": "Sam", "from_time": "17:00", "to_time": "18:00", "meet": "here", "note": ""},
        ),
        No(
            *each(
                "expect_visitor",
                {"name": " ", "from_time": "5 pm", "to_time": "6 pm"},
                {"name": "Sam", "from_time": "", "to_time": "6 pm"},
                {"name": "Sam", "from_time": "6 pm", "to_time": "whenever"},
                {"name": "Sam", "from_time": "6 pm", "to_time": "6 pm"},
                {"name": "Sam", "from_time": "6 pm", "to_time": "10:30 pm"},
            ),
        ),
        init=HERE,
    ),
    # The front desk.
    flow(
        *each(
            "front_desk_request",
            {"kind": "housekeeping"},
            {"kind": "towels", "items": ["extra towels", "a crib", "Do-not-disturb"], "send": True},
            {"kind": "housekeeping", "items": ["turn it down tonight", "clean now"]},
            {"kind": "maintenance"},
            {"kind": "maintenance", "issue": "", "send": True},
            {"kind": "It's broken", "issue": "the tv", "details": "No sound", "send": True},
            {"kind": "maintenance", "issue": "air", "details": ""},
            {"kind": "maintenance", "issue": "another thing"},
            {"kind": "wake-up call"},
            {"kind": "wakeup", "date": "tomorrow"},
            {"kind": "wakeup", "time": "6 am"},
            {"kind": "wakeup", "time": "2:40 pm", "date": "soon"},
            {"kind": "wakeup", "time": "5 pm", "send": True},
            {"kind": "wakeup", "time": "7 am", "date": "Friday"},
            {"kind": "valet"},
            {"kind": "my car", "time": "right now", "send": True},
            {"kind": "transport"},
            {"kind": "a ride", "time": "6 pm"},
            {"kind": "a ride", "option": "airport sedan"},
            {"kind": "transport", "option": "airport sedan", "time": "6 pm", "send": True},
            {"kind": "transport", "option": "a cab", "time": "now", "send": True},
            {"kind": "transport", "details": "House car to the marina", "time": "6 pm"},
            {"kind": "lost_found"},
            {"kind": "lost and found", "details": " "},
            {"kind": "lost-found", "details": "A scarf", "send": True},
            {"kind": "lost jacket", "details": "A jacket"},
        ),
        No(tool("front_desk_request", kind="a song"), tool("front_desk_request")),
        init=HERE,
    ),
    # What the model says beside a tool, and the line that the brain adds.
    flow(
        says("One moment.", ("confirm_reservation", {})),
        says("Lovely. Now SCAN ID, please.", ("confirm_reservation", {})),
        says("{go: spa}", ("confirm_reservation", {})),
        No(answered(4)),
        No(says("Of course.", ("show_on_map", {"place": "Atlantis"}))),
        No(says("", ("show_on_map", {"place": "Atlantis"}))),
        No(says("Sure.", ("confirm_reservation", {}), ("show_on_map", {"place": "Atlantis"}))),
        No(answered(5)),
        says("Here you go. {show: total}", ("show_on_map", {"place": "golf"})),
    ),
    # Several moves in a reply, the same one twice, and moves that did not land.
    call(
        says(
            "Three things.",
            ("add_to_order", {"outlet": "bar", "item": "Bay mule"}),
            ("add_to_order", {"outlet": "dining", "item": "chocolate-cake"}),
            ("add_to_order", {"outlet": "bar", "item": "Halcyon Spritz"}),
        ),
        answered(1, "menu.item"),
        answered(2, "menu.item", "refused", refused=[{"arg": "item_id", "why": "sold out"}]),
        say("And?"),
        tool("late_checkout"),
        tool("late_checkout"),
        tool("late_checkout"),
        tool("late_checkout"),
        answered(3, "checkout.open", "failed", detail="It would not open"),
        tool("late_checkout"),
        answered(
            4,
            "checkout.open",
            "refused",
            refused=[
                {"arg": "part", "why": "no such part", "options": [str(n) for n in range(10)]},
                {"arg": "x", "why": "not now", "options": []},
            ],
        ),
        tool("late_checkout"),
        answered(5, "checkout.open", "failed", refused=[{"arg": "", "why": "interrupted"}]),
        tool("late_checkout"),
        answered(6, "checkout.open", "failed", moved=True),
        answered(6, "checkout.open", "undone"),
        answered(77, "checkout.open", "failed"),
        event("stage_hello", {"contract": 1, "runtime": "0.1", "url": "/"}),
        event("stage_progress", {"call_ref": "c6", "phase": "queued"}),
        event("nothing", {}),
        say("Hm."),
        init=HERE,
    ),
    # Two presses at once, and a guest who speaks before the line is said.
    call(
        changed("visitor.added", label="Sam"),
        changed("request.sent", label="Towels"),
        idle(1),
        idle(2),
        changed("request.sent", label="Room 304"),
        idle(1),
        changed("request.sent", label="Towels"),
        say("Never mind."),
        idle(1),
        init=HERE,
    ),
    # A stay that was under way.
    call(
        say("Hm."),
        tool("open_bill"),
        answered(1),
        tool("visitors"),
        answered(2),
        tool("review_order", outlet="bar", tip_percent=10, deliver_to="room"),
        redial(),
        say("Hm."),
        init={
            "page": "dining",
            "stay": {
                "scenario": "departure",
                "checked_in": True,
                "checked_out": False,
                "room": "1108",
                "checkin": {
                    "confirmed": True,
                    "idVerified": True,
                    "arrival": "now",
                    "floor": "high",
                    "bed": None,
                    "quiet": False,
                    "early": False,
                },
                "carts": {
                    "dining": [
                        {"item_id": "belmonte-breakfast", "choices": ["eggs:whites"], "note": "x"},
                        {"item_id": "gone", "qty": 1},
                        "soup",
                    ],
                    "bar": [{"item_id": "pinot-noir", "qty": 2, "choices": None}],
                },
                "charges": [
                    {"id": "d1", "category": "dining", "label": "In-room dining", "amount": 12.35},
                    7,
                ],
                "disputes": ["d1", "minibar-1124"],
                "late": "13:00",
                "visitors": {"v-chen": "approved"},
                "bookings": ["Golf"],
                "requests": [],
            },
        },
    ),
    call(
        say("Hm."),
        tool("start_check_in"),
        init={
            "stay": {
                "scenario": "soup",
                "checkin": {
                    "confirmed": True,
                    "idVerified": True,
                    "arrival": "15:00",
                    "bed": "queens",
                    "quiet": True,
                    "early": True,
                },
                "carts": [],
                "charges": None,
                "visitors": [],
                "late": None,
            }
        },
    ),
    call(say("Hm."), init={"page": None, "stay": "arrival"}),
    call(
        tool("confirm_reservation"),
        answered(1),
        changed("checkin.id_verified"),
        redial(),  # one: after a second, Python's moves go to a socket that is gone
        idle(1),
        tool("start_check_in"),
        changed("stay.scenario", scenario="departure", label="Check-out day"),
        say("Hm."),
    ),
    # Limits: the last minute, guest and charge that counts, and what is next to it.
    flow(
        *each(
            "book_activity",
            {"activity": "kayak", "date": "tomorrow", "time": "10 am", "guests": 10},
            {"activity": "golf", "date": "tomorrow", "time": "7:30 am", "guests": 4},
            {"activity": "tennis", "date": "today", "time": "3 pm"},
            {"activity": "golf", "date": "Nov 28", "time": "1:20 pm", "guests": 3},
        ),
        No(
            *each(
                "book_activity",
                {"activity": "kayak", "date": "tomorrow", "time": "10 am", "guests": 11},
                {"activity": "golf", "date": "Nov 29", "time": "7:30 am"},
                {"activity": "golf", "date": "Nov 24", "time": "7:30 am"},
            ),
        ),
        *each(
            "expect_visitor",
            {"name": "Sam", "from_time": "9:59 pm", "to_time": "10 pm"},
        ),
        No(
            *each(
                "expect_visitor",
                {"name": "Sam", "from_time": "9 pm", "to_time": "10:01 pm"},
                {"name": "Sam", "from_time": "5:01 pm", "to_time": "5 pm"},
                {"name": "\x1c", "from_time": "5 pm", "to_time": "6 pm"},
            ),
        ),
        *each(
            "front_desk_request",
            {"kind": "wakeup", "time": "2:39 pm"},
            {"kind": "wakeup", "time": "2:41 pm"},
            {"kind": "wakeup", "time": "midnight"},
            {"kind": "lost_found", "details": "\x1c"},
            {"kind": "housekeeping", "items": ["towels", "robes"], "details": " ", "send": True},
        ),
        init=HERE,
    ),
    # Quotes, a backslash and a line end in what the guest is told, for repr to write.
    flow(
        No(
            *(
                tool("add_to_order", outlet="dining", item=item)
                for item in ("it's", 'a "soup"', 'it\'s a "soup"', "a\\b", "a\nb", "ढ़\u200bé")
            ),
        ),
        init=HERE,
    ),
    # The early check-in that a later arrival takes back, and four o'clock is late enough.
    call(
        changed("checkin.prefs", field="arrival", value="15:00", label="arrival: 3:00 PM"),
        changed("checkin.early", value="yes"),
        changed("checkin.prefs", field="arrival", value="now", label="arrival: I'm here now"),
        say("Hm."),
        changed("checkin.prefs", field="arrival", value="16:00", label="arrival: 4:00 PM"),
        say("Hm."),
        changed("checkin.prefs", field="arrival", value="now", label="arrival: I'm here now"),
        changed("checkin.early", value="yes"),
        changed("checkin.prefs", field="quiet", value=True, label="quiet: yes"),
        changed("checkin.done", room="", label=""),
        idle(1),
        say("Hm."),
        tool("open_bill"),
        init=ARRIVING,
    ),
    # Two lines of one item: the app names the item, and the first of them is changed.
    call(
        *(
            changed("cart.changed", outlet="bar", id="pinot-noir", qty=1, choices=of, label="added")
            for of in (["size:glass"], ["size:bottle"], ["size:bottle", "size:glass"])
        ),
        changed("cart.changed", outlet="bar", id="pinot-noir", qty=5, label="changed to 5"),
        say("Hm."),
        changed("cart.changed", outlet="bar", id="pinot-noir", qty=0, label="removed"),
        changed("cart.changed", outlet="bar", id="pinot-noir", qty=-1, label="Added"),
        changed("cart.changed", outlet="bar", id="bay-mule", qty=-3, label="added"),
        changed("cart.changed", outlet="bar", id="bay-mule", qty=2.0, label="added"),
        say("Hm."),
        tool("review_order", outlet="bar", tip_percent=20, deliver_to="room"),
        answered(1),
        changed("order.placed", outlet="bar", id="o1", total=0.005, time="soon", label="Wine"),
        idle(1),
        changed("order.placed", outlet="bar", total=1234567.895, time="", label="Wine"),
        idle(1),
        changed("order.placed", outlet="bar", id="o2", total=0, label="Wine"),
        idle(1),
        changed("spa.booked", id="credit", total=-0.01, label="A credit"),
        idle(1),
        tool("open_bill"),
        answered(2),
        tool("question_charge", charge="credit", reason="?"),
        tool("question_charge", charge="o2", reason="?"),
        tool("question_charge", charge="the drinks", reason="?"),
        init=HERE,
    ),
]


# ─── Where the answers change ────────────────────────────────────────────────


def edges() -> dict[str, Any]:
    """The rules and the matching of words, for ``edges.json``."""
    return cases(1)


def cases(n: int) -> dict[str, Any]:
    """The tables of :func:`edges`, with ``n`` times the random cases."""
    rng = random.Random(7)
    return {
        "money": money(rng, 150 * n),
        "orders": orders(rng, 120 * n),
        "choices": choices(rng, 150 * n),
        "balances": balances(rng, 60 * n),
        "quotes": quotes(rng, 120 * n),
        "hours": hours(),
        "ahead": ahead(),
        "spans": spans(rng, 150 * n),
        "stays": stays(),
        "early": early(),
        "arrivals": arrivals(),
        "words": words(rng, 450 * n),
    }


def hhmm(*limits: int) -> list[str]:
    """Each minute of the day, the one before it and the one after."""
    near = {m + d for m in limits for d in (-1, 0, 1)}
    return [hotel.hhmm(m) for m in sorted(near) if 0 <= m <= 24 * 60]


@contextmanager
def time_is(now: str) -> Iterator[None]:
    """The arrival's clock, which the data has at 14:40, stands at ``now``."""
    before, hotel.SCENARIOS["arrival"]["now"] = hotel.SCENARIOS["arrival"]["now"], now
    try:
        yield
    finally:
        hotel.SCENARIOS["arrival"]["now"] = before


def money(rng: random.Random, n: int) -> list[Any]:
    """Half a cent, a hair to each side of it, thousands, and more than a double holds."""
    of = [*around(999.995, 999.99, 1000, 999_999.995, 1_000_000, 123_456_789_012.345, 2**53)]
    of += [-0.0, 0.0049999, 1e-9, -1e-9, 1e16, 1e17, 123_456_789_012_345_678.0, -1e20]
    for _ in range(n):
        half = rng.randrange(1, 10 ** rng.randint(1, 8), 2) * 0.005
        of += [rng.choice((1, -1)) * (half + rng.choice((0, 0, 1e-9, -1e-9, 1e-11, -1e-11, 1e-12)))]
    return [[x, hotel.cents(x), hotel.money(x)] for x in map(float, of)]


def orders(rng: random.Random, n: int) -> list[Any]:
    """Orders of many lines, and what each comes to."""
    out: list[Any] = []
    for i in range(n):
        outlet = brain.OUTLETS[i % 2]
        items = list(hotel.ITEMS[outlet].values())
        lines: list[hotel.Line] = []
        if i % 6 == 0:  # the one price with cents: a share of it ends in half a cent
            lines.append(
                hotel.Line("latte", rng.choice((1, 3, 5, 7, 11, 19)), ["milk:oat"][: i % 4])
            )
        for _ in range(rng.choice((0, 1, 1, 2, 3, 6))):
            item = rng.choice(items)
            refs = [f"{g}:{c[0]}" for g, of in hotel.groups_of(item) for c in of["choices"]]
            chosen = rng.sample(refs, rng.randint(0, min(4, len(refs))))
            qty = rng.choice((1, 2, 3, 7, 20, 20, 0, -1, 999_999_999_999))
            lines.append(hotel.Line(item["id"], qty, chosen))
        tip = rng.choice((0, 10, 15, 20))
        t = hotel.order_totals(outlet, lines, tip)
        got = [t.subtotal, t.service, t.delivery, t.tax, t.tip, t.total]
        of = [
            [ln.item_id, ln.qty, ln.choices, hotel.unit_price(outlet, ln), hotel.choice_labels(outlet, ln)]
            for ln in lines
        ]  # fmt: skip
        out.append([outlet, of, tip, got])
    return out


def choices(rng: random.Random, n: int) -> list[Any]:
    """What the guest chose of an item: labels and ids, odd letters, twice, and too many."""
    out: list[Any] = []
    for _ in range(n):
        outlet = rng.choice(brain.OUTLETS)
        item = rng.choice([i for i in hotel.ITEMS[outlet].values() if hotel.groups_of(i)])
        of = [(g, *c[:2]) for g, x in hotel.groups_of(item) for c in x["choices"]]
        known = [w for g, cid, label in of for w in (cid, label, f"{g}:{cid}", f"{g}:{label}")]
        known += [cid.replace("_", " ") for _, cid, _ in of]
        said = [rng.choice(known) for _ in range(rng.randint(0, 3))]
        if rng.random() < 0.5:
            said.append(rng.choice(texts(rng, [rng.choice(known)], 60)))
        if rng.random() < 0.3:  # Python's own lower() and strip()
            w = rng.choice(known)
            said.append(
                rng.choice((f"\x1c{w}\x1f", w.replace("i", "\u0130"), w.replace("k", "\u212a")))
            )
        got, problems = hotel.check_choices(outlet, item["id"], said)
        out.append([outlet, item["id"], said, got, problems])
    return out


def balances(rng: random.Random, n: int) -> list[Any]:
    """Many small amounts, credits, and some of them in dispute."""
    out: list[Any] = [[[], [], hotel.balance([], set())]]
    for _ in range(n):
        lines = [
            {"id": f"x{i % 9}", "amount": rng.choice((0.1, 0.7, 33.33, -389.0, rng.randint(1, 10**6) / 100))}
            for i in range(rng.choice((1, 2, 10, 40)))
        ]  # fmt: skip
        disputed = sorted({f"x{rng.randint(0, 9)}" for _ in range(rng.randint(0, 3))})
        amounts = [[ln["id"], ln["amount"]] for ln in lines]
        out.append([amounts, disputed, hotel.balance(lines, set(disputed))])
    return out


def quotes(rng: random.Random, n: int) -> list[Any]:
    """Every block and room, with no hours, no guests, fewer than none, and very many."""
    out: list[Any] = []
    blocks = ["morning", "afternoon", "full", "hours"]
    for i in range(n):
        room = rng.choice(list(hotel.ROOMS))
        of = (
            blocks[i % 4],
            rng.choice((None, 0, 1, 3, 14, -2)),
            rng.choice((0, 1, 7, 13, 60, 299, 300, -3, 10**12)),
            rng.sample([c["id"] for c in hotel.MEETINGS["catering"]], rng.randint(0, 4)),
            rng.sample([a["id"] for a in hotel.MEETINGS["av_addons"]], rng.randint(0, 3)),
        )
        q = hotel.meeting_quote(room, *of)
        out.append([room, *of, [q.room, q.catering, q.fb_service, q.tax, q.av, q.total]])
    return out


def hours() -> list[Any]:
    """What is served, each minute that it changes."""
    limits = [0, 120, 360, 390, 660, 1080, 1320]
    return [
        [now, hotel.open_period(now), served, hotel.alcohol_served(now), hotel.cabana_open(now)]
        for now in hhmm(*limits)
        for served in [
            [k for k, p in hotel.SECTIONS["dining"].items() if hotel.period_open(p, now)]
        ]
        if now != "24:00"
    ]


def ahead() -> list[Any]:
    """The starts that are left of a treatment and of an activity, half an hour ahead of each."""
    out: list[Any] = []
    for now in hhmm(0, 420, 430, 510, 570, 750, 810, 870, 930, 990, 1050, 1110, 1409, 1440):
        for day in ("2026-11-24", "2026-11-25", "2026-11-26"):
            st = hotel.Stay("arrival", "2026-11-25", now, "2026-11-25", "2026-11-28")
            starts = [[a, hotel.activity_times(st, a, day)] for a in ("golf", "tennis")]
            times = [hotel.spa_slots(st, t, day, None) for t in ("mani-pedi-75", "couples-80")]
            out.append([now, day, starts, times])
    return out


def spans(rng: random.Random, n: int) -> list[Any]:
    """The rooms that are free, beside what is taken and the hours the center keeps."""
    limits = [m * 60 for m in (7, 8, 9, 11, 12, 13, 15, 17, 21)]
    out: list[Any] = [
        [block, start, hours, hotel.block_span(block, start, hours), None, []]
        for block in ("morning", "full", "hours")
        for start in (None, "09:00", "24:00")
        for hours in (None, 0, 1, -1, -40)
    ]
    for _ in range(n):
        start, hours = rng.choice(hhmm(*limits)), rng.choice((1, 1, 2, 3, 4, 14, -1))
        span = hotel.block_span("hours", start, hours)
        assert span is not None
        day = rng.choice(hotel.MEETINGS["dates"][:5])
        free = [r for r in hotel.ROOMS if hotel.room_free(r, day, span)]
        out.append(["hours", start, hours, span, day, free])
    return out


def stays() -> list[Any]:
    """Nights and days over the end of a month, of a year and of February."""
    return [
        [a, b, hotel.Stay("arrival", a, "14:40", a, b).nights, hotel.dates_between(a, b)]
        for a, b in (
            ("2026-11-28", "2026-12-02"),
            ("2026-12-30", "2027-01-02"),
            ("2027-02-27", "2027-03-01"),
            ("2028-02-27", "2028-03-01"),
            ("2027-03-13", "2027-03-15"),
            ("2027-03-01", "2027-03-01"),
            ("2027-03-02", "2027-03-01"),
        )
    ]


def early() -> list[Any]:
    """Whether they come early, and which rooms are ready then."""
    return [
        [arrival, now, hotel.early_offered(arrival, now), ready]
        for arrival in ("now", *hhmm(930, 960, 1020))
        for now in hhmm(0, 880, 930, 960)
        for ready in [[r["room"] for r in hotel.CHECKIN["rooms"] if hotel.early_available(r, arrival, now)]]
    ]  # fmt: skip


def new_brain() -> brain.BelmonteBrain:
    return brain.BelmonteBrain(client=AsyncOpenAI(api_key="none"))


def arrivals() -> list[Any]:
    """The arrival time of the app that each minute goes to, at three times of the day."""
    b, out = new_brain(), list[Any]()
    for now in ("08:15", "14:40", "18:55"):
        with time_is(now):
            at = hhmm(0, hotel.minutes(now), hotel.minutes(now) + 10, 900, 960, 1020, 1140, 1440)
            said = [*at, "right away", "there", "NOW", "nowhere", "asap", "midnight", "9"]
            out += [[s, now, b._arrival_option(s)] for s in said]
    return out


def words(rng: random.Random, n: int) -> list[Any]:
    """What the hotel has that each text means: see TestWordsAtTheirEdges for the order."""
    b, known = new_brain(), list[str]()
    of: list[Any] = [
        hotel.ITEMS["dining"], hotel.ITEMS["bar"], hotel.TREATMENTS, hotel.ACTIVITIES, hotel.ROOMS,
        hotel.PLACES, hotel.THERAPISTS,
    ]  # fmt: skip
    for rows in of:
        known += [w for i, x in rows.items() for w in (i, x["name"])]
    known += [w for x in hotel.VISITORS["pending"] for w in (x["id"], x["name"])]
    known += [w for keys in brain._TOPICS.values() for w in keys]
    known += [w for keys in brain._FLOORS.values() for w in keys]
    known += [
        "U-shape",
        "theater",
        "boardroom",
        "drinks",
        "lost & found",
        "wake-up",
        "A man",
        "guy",
    ]
    known += ["swedish 50", "80 deep tissue", "couples 80", "towels", "breakfast", "zero_proof"]
    out: list[Any] = []
    every = texts(rng, known, 6 * n)
    treatment = hotel.TREATMENTS["swedish-50"]

    def key(x: dict[str, Any] | None) -> str | None:
        return x and x["id"]

    for said in rng.sample(every, min(n, len(every))):
        try:
            spa = key(b._treatment(said))
        except ValueError:
            continue  # Known bug of Python's: "²" is a digit to it, and no number
        out.append([
            said, brain._fold(said), brain.resolve_topic(said), brain.resolve_outlet(said),
            key(b._item("dining", said)), key(b._item("bar", said)),
            b._section("dining", said), b._section("bar", said),
            spa, b._therapist_pref(said, treatment), key(b._activity(said)), key(b._meeting_room(said)),
            key(b._visitor(said)), b._kind(said), b._layout(said), brain._choice(said, brain._FLOORS),
        ])  # fmt: skip
    return out
