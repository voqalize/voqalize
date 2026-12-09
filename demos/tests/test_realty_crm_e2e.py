"""Realty CRM: Priya on the brokerage's phone app, end to end over the wire.

The real brain on a real socket, with only the model scripted. The app's part is
played with ``send_ui_event``: it loads the records, edits a field by hand and
confirms a save, as the Flutter example does (``demos/realty_crm/CONTRACT.md``).

Run: ``cd demos && uv run pytest tests/test_realty_crm_e2e.py``
"""

from __future__ import annotations

import asyncio
import json
from datetime import datetime, time, timedelta
from typing import Any

from voqalize_demos.discovery import discover
from voqalize_demos.testing import ScriptedOpenAI, call, reply, reply_and_call

from voqalize.sdk.wire import ConfigureFrame

from ._harness import DemoRig, check_greeting, check_turn, check_voice_pair, demo

discover()

from voqalize_demos._loaded.realty_crm import records as rec  # noqa: E402
from voqalize_demos._loaded.realty_crm.brain import GREETING, RealtyCrmBrain  # noqa: E402

LEADS: list[dict[str, Any]] = [
    {
        "id": "L-1001",
        "name": "Priya Sharma",
        "phone": "9876543210",
        "deal": "buy",
        "bhk": "3bhk",
        "city": "pune",
        "localities": "Baner, Aundh",
        "budget_max": 15000000,
        "status": "contacted",
        "follow_up": "2026-12-04",
    },
    {
        "id": "L-1002",
        "name": "Arjun Nair",
        "phone": "9123456780",
        "deal": "rent",
        "bhk": "2bhk",
        "city": "bengaluru",
        "status": "new",
    },
    {
        "id": "L-1003",
        "name": "Sneha Kulkarni",
        "phone": "9988776655",
        "deal": "buy",
        "bhk": "3bhk",
        "city": "pune",
        "status": "site_visit_scheduled",
        "follow_up": "2026-12-02",
    },
]

PROPERTIES: list[dict[str, Any]] = [
    {
        "id": "P-2001",
        "listing": "sale",
        "property_type": "apartment",
        "bhk": "2bhk",
        "project": "Prestige Lakeside",
        "city": "bengaluru",
        "locality": "Whitefield",
        "price": 9500000,
        "possession": "ready",
        "status": "available",
    },
    {
        "id": "P-2002",
        "listing": "sale",
        "property_type": "apartment",
        "bhk": "2bhk",
        "city": "bengaluru",
        "locality": "HSR Layout",
        "price": 8500000,
        "status": "available",
    },
    {
        # Over the budget band, even widened by a tenth.
        "id": "P-2003",
        "listing": "sale",
        "property_type": "apartment",
        "bhk": "2bhk",
        "city": "bengaluru",
        "locality": "Whitefield",
        "price": 15000000,
        "status": "available",
    },
    {
        # A rental: the lead is buying.
        "id": "P-2004",
        "listing": "rent",
        "property_type": "apartment",
        "bhk": "2bhk",
        "city": "bengaluru",
        "locality": "Whitefield",
        "rent": 35000,
        "status": "available",
    },
    {
        # Fits, but sold.
        "id": "P-2005",
        "listing": "sale",
        "property_type": "apartment",
        "bhk": "2bhk",
        "city": "bengaluru",
        "locality": "Whitefield",
        "price": 9000000,
        "status": "sold",
    },
]

FIND = "Show me the three BHK leads in Pune."
NEW = "New lead, Rahul Verma, plus nine one 98450 12345, wants a two BHK to buy in Whitefield."
BUDGET = "Budget eighty lakh to one crore, from 99acres."
SAVE = "Save it."
MATCH = "Which properties suit him?"

RAHUL = {
    "name": "Rahul Verma",
    "phone": "+91 98450 12345",
    "deal": "buy",
    "bhk": "2bhk",
    "city": "bengaluru",
    "localities": "Whitefield",
}


def _llm() -> ScriptedOpenAI:
    return ScriptedOpenAI(
        {
            FIND: [
                reply_and_call("Pulling those up.", "find_leads", bhk="3bhk", city="pune"),
                reply("Two of them. Sneha Kulkarni's follow-up is due first."),
            ],
            NEW: reply_and_call("Starting the lead.", "new_lead", **RAHUL),
            BUDGET: reply_and_call(
                "Got it.",
                "fill_lead",
                budget_min=8000000,
                budget_max=10000000,
                source="99acres",
            ),
            SAVE: [
                call("read_screen"),
                reply_and_call("Saving it.", "save"),
                reply("Saved."),
            ],
            MATCH: [
                reply_and_call("Let me check.", "match_properties", lead_id="L-1004"),
                reply("Two fit. Prestige Lakeside in Whitefield is the closest."),
            ],
        }
    )


def _brain(rig: DemoRig) -> RealtyCrmBrain:
    assert isinstance(rig.brain, RealtyCrmBrain)
    return rig.brain


def _stt(rig: Any) -> list[tuple[str | None, tuple[str, ...]]]:
    """Each recognizer request the brain sent: its model and its languages."""
    return [
        (r.config.stt.model, tuple(r.config.stt.languages))
        for r in rig.driver.requests
        if isinstance(r, ConfigureFrame) and r.config.stt is not None
    ]


def _outputs(llm: ScriptedOpenAI, request: int) -> list[str]:
    """The tool results filed in one request, as the model reads them."""
    items = llm.captured_inputs[request]
    return [
        json.loads(i["output"])["result"] for i in items if i.get("type") == "function_call_output"
    ]


def _commands(rig: DemoRig, name: str) -> list[dict[str, Any]]:
    return [
        dict(c.get("payload") or {}) for c in rig.driver.ui_commands if c.get("command") == name
    ]


async def test_priya_finds_captures_saves_and_matches() -> None:
    llm = _llm()
    async with demo("realty_crm", llm) as rig:
        greeting = await rig.driver.start_session()
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == GREETING
        check_voice_pair(rig, voice="aurivox-1/priya", language="en")
        assert _stt(rig)[-1] == ("audira-multi", ("en", "hi"))

        await rig.driver.send_ui_event("records_loaded", {"leads": LEADS, "properties": PROPERTIES})
        await asyncio.sleep(0.1)
        assert set(_brain(rig).leads) == {"L-1001", "L-1002", "L-1003"}

        # A search shows its matches, soonest follow-up first, and answers from them.
        check_turn(rig, await rig.driver.user_says(FIND))
        assert rig.command("show_leads")["ids"] == ["L-1003", "L-1001"]
        assert "3 BHK" in rig.command("show_leads")["label"]
        found = _outputs(llm, 1)[-1]
        assert "Sneha Kulkarni" in found and "Priya Sharma" in found

        # A new lead opens filled with what was said, the number down to ten digits.
        check_turn(rig, await rig.driver.user_says(NEW))
        opened = rig.command("new_record")
        assert opened["kind"] == "lead"
        assert opened["values"]["phone"] == "9845012345"
        assert opened["values"]["name"] == "Rahul Verma"

        check_turn(rig, await rig.driver.user_says(BUDGET))
        filled = rig.command("set_fields")
        assert filled == {
            "kind": "lead",
            "values": {"budget_min": 8000000, "budget_max": 10000000, "source": "99acres"},
        }

        # The agent fixes the email by hand; the note names the act, not the value.
        await rig.driver.send_ui_event(
            "field_edited", {"kind": "lead", "field": "email", "value": "rahul@example.in"}
        )
        await asyncio.sleep(0.1)
        form = _brain(rig).form
        assert form is not None and form.values["email"] == "rahul@example.in"

        # Save reads the moved screen first, then saves.
        check_turn(rig, await rig.driver.user_says(SAVE))
        assert rig.command("save_form") == {"kind": "lead"}
        screen = next(o for o in _outputs(llm, 5) if o.startswith("The sales agent is on"))
        assert "rahul@example.in" in screen and "still needed to save: nothing" in screen
        assert _outputs(llm, 6)[-1].startswith("Saving.")

        # The app confirms with the new id, and the mirror takes the record.
        saved = {**RAHUL, "phone": "9845012345", "id": "L-1004", "status": "new"}
        saved |= {"budget_min": 8000000, "budget_max": 10000000, "source": "99acres"}
        await rig.driver.send_ui_event("record_saved", {"kind": "lead", "record": saved})
        await asyncio.sleep(0.1)
        assert "L-1004" in _brain(rig).leads

        # Matching: available, buying, 2 BHK, in budget; Whitefield first.
        check_turn(rig, await rig.driver.user_says(MATCH))
        assert rig.command("show_properties")["ids"] == ["P-2001", "P-2002"]

    # A hand edit's note names the act, never the value, and asks for a read. The
    # save's note names the id and asks for none: the mirror already holds it.
    notes = [str(i.get("content")) for i in llm.captured_inputs[-1] if i.get("role") == "user"]
    reads = [n for n in notes if "read_screen()" in n]
    assert any("changed email on the lead form" in n for n in reads)
    assert not any("rahul@example.in" in n for n in notes)
    assert any("saved as L-1004" in n for n in notes)
    assert not any("saved as L-1004" in n for n in reads)


async def test_a_call_starts_from_the_screen_without_a_read() -> None:
    """The app's state on connect reaches the mirror silently, so the first
    request acts at once: no note, no read_screen hop, no stale refusal."""
    llm = ScriptedOpenAI(
        {
            "Save it.": [reply_and_call("Saving it.", "save"), reply("Saved.")],
        }
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event("records_loaded", {"leads": LEADS, "properties": []})
        # Reconnected onto a new lead the agent had half typed.
        await rig.driver.send_ui_event(
            "screen_synced",
            {
                "screen": "lead",
                "record_id": None,
                "values": {"name": "Meena Iyer", "phone": "9845012345", "status": "new"},
                "dirty": True,
                "shown": {"lead": {"label": "3 BHK leads", "ids": ["L-1003"]}, "property": None},
            },
        )
        # An old app still says where it is on connect; the mirror already knows.
        await rig.driver.send_ui_event("screen_shown", {"screen": "lead", "record_id": None})
        await asyncio.sleep(0.1)
        brain = _brain(rig)
        assert brain.form is not None and brain.form.values["name"] == "Meena Iyer"
        assert brain.shown["lead"] == ("3 BHK leads", ["L-1003"])

        check_turn(rig, await rig.driver.user_says("Save it."))
        assert rig.command("save_form") == {"kind": "lead"}
        assert not any("read_screen()" in str(i.get("content")) for i in llm.captured_inputs[0])


async def test_match_uses_the_form_as_it_stands() -> None:
    llm = ScriptedOpenAI(
        {
            "New lead, Kiran, buying a 2 BHK in Whitefeld.": reply_and_call(
                "Starting it.",
                "new_lead",
                name="Kiran",
                deal="buy",
                bhk="2bhk",
                city="bengaluru",
                localities="Whitefeld",
            ),
            "What fits him?": [
                reply_and_call("Let me check.", "match_properties"),
                reply("Prestige Lakeside fits."),
            ],
        }
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event("records_loaded", {"leads": LEADS, "properties": PROPERTIES})
        check_turn(rig, await rig.driver.user_says("New lead, Kiran, buying a 2 BHK in Whitefeld."))
        # Speech to text misspelled the place; the form gets the book's spelling.
        assert rig.command("new_record")["values"]["localities"] == "Whitefield"
        check_turn(rig, await rig.driver.user_says("What fits him?"))
        assert rig.command("show_properties")["ids"], "an unsaved lead still matches"


async def test_end_call_only_on_goodbye() -> None:
    llm = ScriptedOpenAI(
        {
            "Find Priya.": [
                reply_and_call("Ending.", "end_call"),
                reply("Sorry, what else?"),
            ],
            "Thanks, bye.": reply_and_call("Bye for now.", "end_call"),
        }
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        check_turn(rig, await rig.driver.user_says("Find Priya."))
        assert "end_call" not in rig.actions()
        check_turn(rig, await rig.driver.user_says("Thanks, bye."))
        assert "end_call" in rig.actions()


async def test_the_reply_follows_the_agent_into_hindi_and_back() -> None:
    """A Hindi turn is answered by Priya's Hindi voice under the Hinglish
    prompt, with the recognizer still hearing both; English takes it back. A
    short turn alone moves nothing."""
    llm = ScriptedOpenAI({})
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("haan theek hai", language="hi")
        assert len(_stt(rig)) == 1
        check_turn(rig, await rig.driver.user_says("मुझे व्हाइटफील्ड वाले लीड दिखाओ", language="hi"))
        assert _stt(rig)[-1] == ("audira-multi", ("hi", "en"))
        check_voice_pair(rig, voice="aurivox-1/priya", language="hi")
        assert "Hinglish" in llm.captured_instructions[-1]

        check_turn(
            rig, await rig.driver.user_says("show me the leads in Whitefield", language="en")
        )
        check_voice_pair(rig, voice="aurivox-1/priya", language="en")
        assert "Indian English" in llm.captured_instructions[-1]


async def test_a_hindi_goodbye_ends_the_call() -> None:
    llm = ScriptedOpenAI({"ठीक है, बाय": reply_and_call("ठीक है, बाय!", "end_call")})
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        check_turn(rig, await rig.driver.user_says("ठीक है, बाय", language="hi"))
        assert "end_call" in rig.actions()


async def test_save_refuses_a_lead_without_a_valid_mobile() -> None:
    llm = ScriptedOpenAI(
        {
            "New lead, Meena Iyer.": reply_and_call("Starting it.", "new_lead", name="Meena Iyer"),
            SAVE: [reply_and_call("Saving.", "save"), reply("I need her mobile number.")],
        }
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event("records_loaded", {"leads": [], "properties": []})
        check_turn(rig, await rig.driver.user_says("New lead, Meena Iyer."))
        check_turn(rig, await rig.driver.user_says(SAVE))
        assert "save_form" not in rig.actions()
        assert "a mobile number" in _outputs(llm, 2)[-1]


def _calls() -> list[dict[str, Any]]:
    """The phone's call log, newest first: a stranger who rang just now, a missed
    call from a lead last evening, and an old outgoing call to another lead."""
    now = datetime.combine(rec.today_ist(), time(11, 30))
    return [
        {
            "phone": "+91 99001 22334",
            "name": "Meena Iyer",
            "direction": "incoming",
            "at": (now - timedelta(minutes=5)).isoformat(),
            "seconds": 240,
        },
        {
            "phone": "9988776655",
            "name": "Sneha K",
            "direction": "missed",
            "at": (now - timedelta(hours=16)).isoformat(),
            "seconds": 0,
        },
        {
            "phone": "9123456780",
            "name": None,
            "direction": "outgoing",
            "at": (now - timedelta(days=3)).isoformat(),
            "seconds": 75,
        },
    ]


def _dated_leads() -> list[dict[str, Any]]:
    today = rec.today_ist()
    day = lambda n: (today + timedelta(days=n)).isoformat()  # noqa: E731
    return [
        LEADS[0] | {"follow_up": day(0)},
        LEADS[1] | {"follow_up": day(-2)},
        LEADS[2] | {"follow_up": day(0)},
        {
            "id": "L-1009",
            "name": "Rahul Desai",
            "phone": "9825098250",
            "status": "booked",
            "follow_up": day(-5),
        },
        {
            "id": "L-1010",
            "name": "Divya Menon",
            "phone": "9746097460",
            "status": "new",
            "follow_up": day(3),
        },
    ]


async def test_the_caller_becomes_a_lead_and_a_known_number_opens_its_lead() -> None:
    llm = ScriptedOpenAI(
        {
            "Add the person I just spoke to.": [
                reply_and_call("Adding them.", "add_caller"),
                reply("Meena Iyer is in. What is she looking for?"),
            ],
            "Add the one who rang last night.": [
                reply_and_call("Checking.", "add_caller", phone="99887 76655"),
                reply("That is Sneha Kulkarni, already a lead."),
            ],
        }
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event("records_loaded", {"leads": LEADS, "properties": []})
        await rig.driver.send_ui_event("calls_loaded", {"calls": _calls()})
        await asyncio.sleep(0.1)

        check_turn(rig, await rig.driver.user_says("Add the person I just spoke to."))
        opened = rig.command("new_record")
        assert opened["kind"] == "lead"
        assert opened["values"]["name"] == "Meena Iyer"
        assert opened["values"]["phone"] == "9900122334"
        assert opened["values"]["notes"].startswith("First call ")

        check_turn(rig, await rig.driver.user_says("Add the one who rang last night."))
        assert rig.command("open_record") == {"kind": "lead", "id": "L-1003"}
        assert len(_commands(rig, "new_record")) == 1


async def test_a_call_is_logged_on_its_lead_and_saved() -> None:
    llm = ScriptedOpenAI(
        {
            "Log that call with Arjun: he wants to see flats on Saturday.": [
                reply_and_call(
                    "Logging it.",
                    "log_call",
                    lead_id="L-1002",
                    note="Wants to see flats on Saturday.",
                    status="site_visit_scheduled",
                    follow_up="2026-12-12",
                ),
                reply("Logged, site visit Saturday."),
            ],
        }
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event("records_loaded", {"leads": LEADS, "properties": []})
        await rig.driver.send_ui_event("calls_loaded", {"calls": _calls()})
        await asyncio.sleep(0.1)

        check_turn(
            rig,
            await rig.driver.user_says(
                "Log that call with Arjun: he wants to see flats on Saturday."
            ),
        )
        update = rig.command("update_record")
        assert update["kind"] == "lead" and update["id"] == "L-1002"
        assert update["values"]["status"] == "site_visit_scheduled"
        assert update["values"]["follow_up"] == "2026-12-12"
        # The note names the call it came from: Arjun's outgoing call three days ago.
        assert "outgoing call, 1 min: Wants to see flats on Saturday." in update["values"]["notes"]
        assert _brain(rig).leads["L-1002"]["status"] == "site_visit_scheduled"


async def test_the_briefing_orders_the_day_and_a_lead_moves_without_a_form() -> None:
    friday = "2026-12-11"
    llm = ScriptedOpenAI(
        {
            "What's on today?": [
                reply_and_call("Let me look.", "briefing"),
                reply("Sneha's site visit first."),
            ],
            "Move Arjun to Friday.": [
                reply_and_call("Moving it.", "update_lead", lead_id="L-1002", follow_up=friday),
                reply("Done."),
            ],
        }
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event(
            "records_loaded", {"leads": _dated_leads(), "properties": []}
        )
        await rig.driver.send_ui_event("calls_loaded", {"calls": _calls()})
        await asyncio.sleep(0.1)

        check_turn(rig, await rig.driver.user_says("What's on today?"))
        shown = rig.command("show_leads")
        # Site visit, then overdue, then due today; booked leads are never in the plan.
        assert shown["ids"] == ["L-1003", "L-1002", "L-1001"]
        assert shown["label"] == "today's plan"
        brief = _outputs(llm, 1)[-1]
        assert "Site visits today" in brief and "Missed calls since yesterday" in brief
        assert "missed: Sneha Kulkarni, lead L-1003" in brief
        assert "Rahul Desai" not in brief

        check_turn(rig, await rig.driver.user_says("Move Arjun to Friday."))
        assert rig.command("update_record") == {
            "kind": "lead",
            "id": "L-1002",
            "values": {"follow_up": friday},
        }
        assert "open_record" not in rig.actions()


async def test_phone_tools_say_when_the_call_log_is_not_allowed() -> None:
    llm = ScriptedOpenAI(
        {"Who called?": [reply_and_call("Checking.", "recent_calls"), reply("I can't see them.")]}
    )
    async with demo("realty_crm", llm) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event("calls_loaded", {"calls": [], "allowed": False})
        await asyncio.sleep(0.1)
        check_turn(rig, await rig.driver.user_says("Who called?"))
        assert "has not allowed it" in _outputs(llm, 1)[-1]


def test_rules() -> None:
    assert rec.mobile("+91 98450-12345") == "9845012345"
    assert rec.mobile("09845012345") == "9845012345"
    assert rec.problems("lead", {"name": "A", "phone": "12345"}) == [
        "a valid ten-digit mobile number"
    ]
    assert rec.problems("property", {"listing": "rent", "property_type": "villa"}) == [
        "the city",
        "the locality",
        "the monthly rent",
    ]
    assert rec.rupees(8500000) == "₹85 lakh"
    assert rec.rupees(12500000) == "₹1.25 crore"
    assert rec.rupees(35000) == "₹35,000"
    # Speech-to-text spellings still find the place, and unlike places stay apart.
    found = rec.find_properties(
        {p["id"]: p for p in PROPERTIES}, rec.PropertyQuery(text="Whitefeld")
    )
    assert set(found) == {p["id"] for p in PROPERTIES if p.get("locality") == "Whitefield"}
    assert rec.spell_locality("koramangla", ["Koramangala", "Whitefield"]) == "Koramangala"
    assert rec.spell_locality("Whitehall", ["Whitefield"]) == "Whitehall"
