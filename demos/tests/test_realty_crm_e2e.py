"""Realty CRM: Emily on the brokerage's phone app, end to end over the wire.

The real brain on a real socket, with only the model scripted. The app's part is
played with ``send_ui_event``: it loads the records, edits a field by hand and
confirms a save, as the Flutter example does (``demos/realty_crm/CONTRACT.md``).

Run: ``cd demos && uv run pytest tests/test_realty_crm_e2e.py``
"""

from __future__ import annotations

import asyncio
import json
from typing import Any

from voqalize_demos.discovery import discover
from voqalize_demos.testing import ScriptedOpenAI, call, reply, reply_and_call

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


async def test_emily_finds_captures_saves_and_matches() -> None:
    llm = _llm()
    async with demo("realty_crm", llm) as rig:
        greeting = await rig.driver.start_session()
        check_greeting(rig, greeting)
        assert greeting is not None and greeting.text == GREETING
        check_voice_pair(rig, voice="aurivox-1/emily", language="en")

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
        screen = next(o for o in _outputs(llm, 5) if o.startswith("The agent is on"))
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

    # Every note the app's events made named the act and never the value.
    notes = [
        str(i.get("content"))
        for i in llm.captured_inputs[-1]
        if i.get("role") == "user" and "read_screen()" in str(i.get("content"))
    ]
    assert any("changed email on the lead form" in n for n in notes)
    assert not any("rahul@example.in" in n for n in notes)
    assert any("saved as L-1004" in n for n in notes)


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
