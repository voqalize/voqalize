"""What the belmonte brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

from typing import Any

from pytable import Call, Step, call, idle, message, redial, say, tool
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
]
