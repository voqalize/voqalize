"""What the realty_crm brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import difflib
import http.server
import json
import os
import random
import threading
from typing import Any

from fastapi import FastAPI
from fastapi.testclient import TestClient
from pytable import NOW, Step, call, idle, message, redial, say, tool
from voqalize_demos._loaded.realty_crm import brain, routes
from voqalize_demos._loaded.realty_crm import records as rec
from voqalize_demos.testing import Reply, reply

LEADS: list[dict[str, Any]] = [
    {"id": "L-1", "name": "Priya Sharma", "phone": "9876543210", "email": "priya@example.in", "source": "magicbricks", "status": "contacted", "deal": "buy", "property_type": "apartment", "bhk": "3bhk", "city": "pune", "localities": "Baner, Aundh", "budget_min": 12000000, "budget_max": 15000000, "possession": "ready", "purpose": "self_use", "home_loan": True, "follow_up": "2026-12-04", "notes": "Prefers a high floor."},
    {"id": "L-2", "name": "Arjun Nair", "phone": "+91 91234 56780", "source": "99acres", "status": "new", "deal": "rent", "property_type": "apartment", "bhk": "2bhk", "city": "bengaluru", "localities": "Whitefield", "budget_max": 40000, "possession": "any", "follow_up": "2026-12-08"},
    {"id": "L-3", "name": "Sneha Kulkarni", "phone": "9988776655", "source": "walk_in", "status": "site_visit_scheduled", "deal": "buy", "property_type": "apartment", "bhk": "2bhk", "city": "bengaluru", "localities": "Bellandur, Koramangala", "budget_max": 9000000, "follow_up": "2026-12-08"},
    {"id": "L-4", "name": "Rahul Desai", "phone": "9765432109", "status": "booked", "deal": "buy", "city": "pune", "follow_up": "2026-12-01"},
    {"id": "L-5", "name": "Farah Khan", "source": "google_ads", "status": "negotiation", "city": "delhi_ncr", "budget_min": 9999999, "budget_max": 20000000},
    {"id": "L-6", "name": "Dev Mehta", "phone": "98200", "status": "lost", "city": "mumbai", "deal": "rent"},
    {"id": 7, "phone": "9811198111", "status": "site_visit_done", "property_type": "villa", "budget_max": 12500000, "follow_up": None},
    {"id": "L-8", "name": "Zoya", "status": "new", "follow_up": "2026-12-03", "budget_min": 0, "budget_max": 0},
]  # fmt: skip
PROPERTIES: list[dict[str, Any]] = [
    {"id": "P-1", "listing": "sale", "property_type": "apartment", "bhk": "2bhk", "project": "Prestige Lakeside", "city": "bengaluru", "locality": "Whitefield", "carpet_area": 1180, "floor": 0, "total_floors": 14, "facing": "north_east", "furnishing": "semi_furnished", "price": 9500000, "possession": "ready", "rera": "PRM/KA/RERA/1251", "amenities": ["lift", "gym", "covered_parking"], "owner_name": "K. Rao", "owner_phone": "9845098450", "status": "available"},
    {"id": "P-2", "listing": "sale", "property_type": "apartment", "bhk": "2bhk", "city": "bengaluru", "locality": "Bellandur", "price": 8500000, "possession": "under_construction", "status": "available", "amenities": ["lift"]},
    {"id": "P-3", "listing": "sale", "property_type": "apartment", "bhk": "2bhk", "project": "Sobha Dream", "city": "bengaluru", "locality": "Koramangala", "price": 9900000, "status": "available"},
    {"id": "P-4", "listing": "rent", "property_type": "apartment", "bhk": "2bhk", "project": "Brigade Heights", "city": "bengaluru", "locality": "Whitefield", "rent": 35000, "deposit": 200000, "furnishing": "fully_furnished", "status": "available", "amenities": ["lift", "power_backup"]},
    {"id": "P-5", "listing": "sale", "property_type": "apartment", "bhk": "2bhk", "city": "bengaluru", "locality": "Bellandur", "price": 9000000, "status": "sold"},
    {"id": "P-6", "listing": "sale", "property_type": "villa", "bhk": "5bhk_plus", "project": "Palm Meadows", "city": "bengaluru", "locality": "Whitehall", "price": 125000000, "status": "on_hold", "furnishing": "unfurnished"},
    {"id": "P-7", "listing": "sale", "property_type": "apartment", "bhk": "3bhk", "city": "pune", "locality": "Baner", "price": 16400000, "possession": "ready", "status": "available"},
    {"id": "P-8", "listing": "sale", "property_type": "apartment", "bhk": "3bhk", "city": "pune", "locality": "Kothrud", "price": 13000000, "status": "available"},
    {"id": "P-9", "listing": "rent", "property_type": "commercial", "city": "mumbai", "locality": "Andheri East", "status": "available"},
    {"id": "P-10", "listing": "sale", "property_type": "plot", "city": "hyderabad", "locality": "Gachibowli", "price": 9999999, "status": "available"},
]  # fmt: skip
CALLS_MADE: list[dict[str, Any]] = [
    {"phone": "+91 99001 22334", "name": "Meena Iyer", "direction": "incoming", "at": "2026-12-08T10:05:00", "seconds": 150},
    {"phone": "+919988776655", "name": "Sneha K", "direction": "missed", "at": "2026-12-08T09:12:00.123", "seconds": 0},
    {"phone": "+919811122233", "name": None, "direction": "missed", "at": "2026-12-07T20:15:00", "seconds": 0},
    {"phone": "", "name": None, "direction": "rejected", "at": "2026-12-07T00:00:00+05:30", "seconds": 0},
    {"phone": "9123456780", "name": "Arjun", "direction": "outgoing", "at": "2026-12-05T18:05:30", "seconds": 90},
    {"phone": "022 2345 6789", "name": "Bank", "direction": "outgoing", "at": None, "seconds": 59},
    {"phone": "9988776655", "name": None, "direction": "missed", "at": "2026-12-06T23:59:59", "seconds": 0},
    {"phone": "9811122233", "name": None, "direction": "missed", "at": "2026-11-30T11:00:00", "seconds": 0},
    {"phone": "09900122334", "name": "Meena Iyer", "direction": "incoming", "at": "2026-11-29T11:00:00", "seconds": 60},
    {"phone": "+14155550100", "name": None, "at": "not a time"},
]  # fmt: skip


def event(name: str, **payload: Any) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


LOADED = event("records_loaded", leads=LEADS, properties=PROPERTIES)
PHONE = event("calls_loaded", calls=CALLS_MADE, allowed=True)
LOOK = tool("read_screen")
EVERY_LEAD_FIELD = {
    "name": "Rahul Verma",
    "phone": "+91 98450-12345",
    "email": "rahul@example.in",
    "source": "99acres",
    "status": "contacted",
    "deal": "buy",
    "property_type": "independent_house",
    "bhk": "1rk",
    "city": "delhi_ncr",
    "localities": "Belindur, , koramangla ,Whitehall Road",
    "budget_min": 8000000,
    "budget_max": "10000000",
    "possession": "under_construction",
    "purpose": "investment",
    "home_loan": False,
    "follow_up": "2026-12-14",
    "notes": "Two lines,\nand “quotes” & <tags>.",
}
EVERY_PROPERTY_FIELD = {
    "listing": "rent",
    "property_type": "commercial",
    "bhk": "4bhk",
    "project": "Sky Court",
    "city": "ahmedabad",
    "locality": "gachibowly",
    "carpet_area": 1500,
    "floor": 0,
    "total_floors": 3,
    "facing": "south_west",
    "furnishing": "fully_furnished",
    "price": 99999,
    "rent": 125000,
    "deposit": 0,
    "possession": "under_construction",
    "rera": "R-1",
    "amenities": ["swimming_pool", "play_area", "security"],
    "owner_name": "O'Brien",
    "owner_phone": "091234 56780",
    "status": "on_hold",
}

# Each value of each choice, once in a search: the labels, and what the app is sent.
SEARCHES = [
    *({"status": v} for v in rec.choices(rec.LeadStatus)),
    *({"source": v} for v in rec.choices(rec.Source)),
    *({"city": v, "deal": d} for v in rec.choices(rec.City) for d in ("buy", "rent")),
]
PROPERTY_SEARCHES = [
    *({"property_type": v} for v in rec.choices(rec.PropertyType)),
    *({"bhk": v} for v in rec.choices(rec.Bhk)),
    *({"status": v} for v in rec.choices(rec.PropertyStatus)),
    *({"furnishing": v} for v in rec.choices(rec.Furnishing)),
    *({"amenities": [v]} for v in rec.choices(rec.Amenity)),
]

CALLS = [
    # The opening, and a call on which the app has said nothing yet.
    call(
        LOOK,
        tool("find_leads"),
        tool("find_properties", city="pune"),
        tool("match_properties", lead_id="L-1"),
        tool("briefing"),
        tool("open_record", kind="lead", id="L-1"),
        tool("update_lead", lead_id="L-1", status="lost"),
        tool("save"),
        tool("recent_calls"),
        tool("add_caller"),
        tool("log_call", note="Spoke."),
        tool("end_call"),
        idle(1),
        idle(2),
        event("records_loaded", leads=LEADS[:2], properties=[]),
        tool("find_leads"),
        event("records_loaded", leads=[*LEADS[2:4], LEADS[0] | {"name": "Priya S"}], properties=[]),
        tool("find_leads"),
        event("records_loaded", leads=[{"name": "No id"}], properties=PROPERTIES),
        tool("find_properties"),
        event("records_loaded", leads=LEADS, properties=[PROPERTIES[0], {"locality": "None"}]),
        tool("find_leads"),
        tool("find_properties"),
        event("records_loaded", leads=LEADS),
        event("records_loaded", leads=[None], properties=[]),
        event("records_loaded", leads=LEADS, properties=PROPERTIES, more=1),
        tool("find_properties"),
        LOOK,
        idle(1),
    ),
    # Searching.
    call(
        LOADED,
        tool("find_leads"),
        LOOK,
        tool("find_leads", bhk="3bhk", city="pune"),
        tool("find_leads", text="priya"),
        tool("find_leads", text="Belindur"),
        tool("find_leads", text="98765"),
        tool("find_leads", text="+91 98765"),
        tool("find_leads", text="kulkarny sneha"),
        tool("find_leads", text=""),
        tool("find_leads", text="nobody at all"),
        LOOK,
        tool("find_leads", follow_up_by="2026-12-04"),
        tool("find_leads", follow_up_by="2026-12-08", status="new", source="99acres", deal="rent"),
    ),
    call(
        LOADED,
        *(tool("find_leads", **q) for q in SEARCHES),
    ),
    call(
        LOADED,
        *(tool("find_properties", **q) for q in PROPERTY_SEARCHES),
    ),
    call(
        LOADED,
        tool("find_properties", listing="rent"),
        tool("find_properties", listing="sale", max_amount=9500000),
        LOOK,
        tool("find_properties", min_amount=9500000, max_amount=20000000, bhk="2bhk"),
        tool("find_properties", min_amount=0, max_amount=0),
        tool("find_properties", max_amount="35000"),
        tool("find_properties", amenities=["lift", "gym"], text="lakeside"),
        tool("find_properties", text="rera 1251"),
        tool("find_properties", text="banar"),
        tool("find_properties", text="bner"),
        tool("find_properties", listing="sale", city="kolkata"),
        LOOK,
    ),
    call(
        LOADED,
        tool("match_properties"),
        tool("match_properties", lead_id="L-99"),
        tool("match_properties", lead_id=""),
        *(tool("match_properties", lead_id=str(r["id"])) for r in LEADS),
        tool("go_to", screen="leads"),
        LOOK,
        tool("go_to", screen="properties"),
        LOOK,
    ),
    call(
        LOADED,
        # A place is spelled as the first record that names it does.
        event("records_loaded", leads=[], properties=[{"id": "P-11", "locality": "WHITEFIELD"}]),
        tool("new_property", locality="whitefield"),
        LOOK,
        # Refused: what is told differs, that nothing is shown does not.
        tool("find_leads", city="goa"),
        tool("find_properties", amenities=["helipad"]),
        tool("find_properties", min_amount=1.5),
        tool("open_record", kind="tenant", id="L-1"),
        tool("open_record", kind="lead"),
        tool("go_to", screen="lead"),
        tool("log_call"),
        tool("log_call", note=5),
        tool("new_lead", home_loan="perhaps"),
        # Taken: a field nobody knows, and a value written another way.
        tool("find_leads", city="pune", colour="red"),
        tool("new_lead", home_loan="yes", budget_max=9000000.0),
        LOOK,
    ),
    # Forms.
    call(
        LOADED,
        tool("open_record", kind="lead", id="L-1"),
        LOOK,
        tool("open_record", kind="lead", id="7"),
        LOOK,
        tool("save"),
        tool("open_record", kind="property", id="P-1"),
        LOOK,
        tool("open_record", kind="property", id="L-1"),
        tool("new_lead"),
        LOOK,
        tool("save"),
        tool("fill_lead", name="Rahul"),
        tool("save"),
        tool("fill_lead", phone="12345"),
        tool("save"),
        tool("fill_lead", phone="+91 98450 12345", budget_min=9000000, budget_max=8000000),
        LOOK,
        tool("save"),
        tool("fill_lead", budget_min=8000000),
        tool("fill_lead", clear=["budget_min", "nothing_like_it", "name"]),
        tool("fill_lead", name="", notes=""),
        LOOK,
        tool("fill_lead", name="Rahul V", clear=["name"]),
        tool("fill_lead", name="Rahul V"),
        tool("fill_lead"),
        tool("fill_lead", clear=[]),
        tool("save"),
        tool("match_properties"),
        tool("fill_lead", **EVERY_LEAD_FIELD),
        LOOK,
        tool("match_properties"),
        tool("new_lead", **EVERY_LEAD_FIELD),
        tool("match_properties"),
        LOOK,
    ),
    call(
        LOADED,
        tool("new_lead", localities=" , ", name="  "),
        tool("save"),
        tool("fill_property"),
        LOOK,
        tool("save"),
        tool("fill_property", listing="sale", property_type="plot"),
        tool("fill_property", city="pune", locality="KOTHRUD", owner_phone="99"),
        tool("save"),
        tool("fill_property", price=1, owner_phone=""),
        tool("save"),
        tool("fill_property", listing="rent", amenities=[]),
        LOOK,
        tool("save"),
        tool("fill_property", **EVERY_PROPERTY_FIELD),
        LOOK,
        tool("go_to", screen="properties"),
        tool("new_property", **EVERY_PROPERTY_FIELD, clear=["rent"]),
        LOOK,
        tool("fill_lead", name="Asha"),
        LOOK,
        tool("find_leads", status="new"),
        tool("new_property", bhk="2bhk"),
        tool("open_record", kind="property", id="P-4"),
        tool("fill_property", rent=36000),
        tool("open_record", kind="property", id="P-4"),
        LOOK,
    ),
    # What the agent does by hand.
    call(
        LOADED,
        event("screen_shown", screen="leads"),
        event("screen_shown", screen="properties"),
        event("screen_shown", screen="property", record_id="P-4"),
        event("screen_shown", screen="property", record_id="P-4"),
        event("screen_shown", screen="property"),
        LOOK,
        event("field_edited", kind="lead", field="name", value="Not this form"),
        event("field_edited", kind="property", field="rent", value=41000),
        event("field_edited", kind="property", field="amenities", value=[]),
        event("field_edited", kind="property", field="owner_name", value=""),
        event("field_edited", kind="property", field="furnishing"),
        event("field_edited", kind="property", field="deposit", value=0),
        event("field_edited", kind="property", field="total_floors", value=0),
        LOOK,
        event("screen_shown", screen="lead", record_id="L-1"),
        event("screen_shown", screen="lead"),
        event("field_edited", kind="lead", field="home_loan", value=False),
        event("field_edited", kind="lead", field="budget_max", value=150000),
        LOOK,
        event("screen_shown", screen="lead", record_id="L-99"),
        LOOK,
        event("screen_shown", screen="property"),
        event("screen_shown", screen="property"),
        event("screen_shown", screen="property", record_id=""),
        event("field_edited", kind="property", field="listing", value="sale"),
        tool("save"),
        event("save_refused", kind="property", missing=["the city", "the locality"]),
        event("save_refused", kind="lead", missing=[]),
        LOOK,
        event("record_saved", kind="lead", record=LEADS[0] | {"id": "L-20", "name": "Nisha"}),
        LOOK,
        event("record_saved", kind="property", record=PROPERTIES[3] | {"rent": 100000, "bhk": None}),
        LOOK,
        event("record_saved", kind="property", record={"id": 5}),
        event("record_saved", kind="property", record={}),
        event("record_updated", kind="lead", record=LEADS[1] | {"status": "lost"}),
        event("record_updated", kind="lead", record={"status": "lost"}),
        tool("find_leads", status="lost"),
        event("list_searched", kind="lead", text="Baner"),
        LOOK,
        event("list_searched", kind="property", text="whitefeild"),
        event("screen_shown", screen="properties"),
        LOOK,
        event("list_searched", kind="property", text="nothing like this"),
        LOOK,
        event("list_searched", kind="property", text=""),
        event("list_searched", kind="lead", text=""),
        LOOK,
        # Not understood, or not for this brain.
        event("screen_shown", screen="settings"),
        event("field_edited", kind="tenant", field="name", value="x"),
        event("theme_changed", dark=True),
        event("list_searched", kind="lead"),
        message("client-message", {"t": "list_searched", "d": {"kind": "lead", "text": "Dev"}}),
        message("ui-event", {"event": "calls_loaded"}),
        LOOK,
    ),
    # A call that starts, or goes on, in the middle of something.
    call(
        event("screen_synced", screen="lead", record_id="L-1"),
        LOADED,
        LOOK,
        event("screen_synced", screen="lead", values={"name": "Meena", "phone": "9845012345", "status": "new"}, dirty=True, shown={"lead": {"label": "3 BHK leads", "ids": ["L-3", 7]}, "property": None}),
        LOOK,
        tool("save"),
        LOOK,
        event("save_refused", kind="lead", missing=["the city"]),
        LOOK,
        tool("log_call", note="Spoke."),
        event("screen_synced", screen="property", record_id="P-4"),
        LOOK,
        event("screen_synced", screen="leads", shown={"lead": {"label": None, "ids": ["L-3", "L-99"]}, "property": {"label": "broken"}}),
        LOOK,
        event("screen_synced", screen="properties", shown={"property": {"ids": []}, "tenant": {"ids": [1]}}),
        LOOK,
        event("screen_synced", screen="properties", shown={"property": {"ids": "P-1", "label": "text"}}),
        LOOK,
        event("screen_synced", screen="property", record_id="P-99", values=None),
        LOOK,
        event("screen_synced", screen="property", values={}),
        LOOK,
        event("screen_synced", screen="lead", values=5),
        say("Thanks.", reply("Anytime.")),  # pytable reads a tool's results from the next request
        redial(),
        LOOK,
        tool("find_leads"),
    ),
    # The phone.
    call(
        LOADED,
        event("calls_loaded", calls=[], allowed=False),
        tool("recent_calls"),
        tool("add_caller"),
        tool("briefing"),
        event("calls_loaded"),
        tool("recent_calls", missed_only=True),
        PHONE,
        tool("recent_calls"),
        tool("recent_calls", missed_only=True),
        LOOK,
        tool("new_lead", name="Half done"),
        tool("recent_calls", missed_only=True),
        tool("briefing"),
        LOOK,
    ),
    call(
        LOADED,
        PHONE,
        tool("add_caller"),
        LOOK,
        tool("fill_lead", bhk="2bhk"),
        tool("add_caller", phone="98111 22233"),
        tool("add_caller", phone="+91 99887 76655"),
        LOOK,
        tool("add_caller", phone="9800098000"),
        tool("add_caller", phone="14155550100"),
        tool("add_caller", phone="unknown"),
        LOOK,
        tool("add_caller", phone=""),
        tool("add_caller", phone="022 2345 6789"),
        tool("go_to", screen="leads"),
        tool("log_call", note="Wants a visit.", status="site_visit_scheduled"),
        tool("log_call", lead_id="L-2", note="Moved.", status="contacted", follow_up="2026-12-10"),
        tool("log_call", lead_id="L-3", note="Rang back."),
        tool("log_call", lead_id="L-5", note="No number."),
        tool("log_call", lead_id="L-1", note="Not on the phone.", follow_up=""),
        tool("log_call", lead_id="L-99", note="Nobody."),
        tool("log_call", lead_id="", note="Nobody."),
        tool("open_record", kind="lead", id="L-3"),
        tool("fill_lead", notes="Typed, not saved"),
        tool("log_call", note=""),
        LOOK,
        tool("update_lead", lead_id="L-3", note="Later", follow_up="2026-12-11"),
        LOOK,
        tool("update_lead", lead_id="L-3"),
        tool("update_lead", lead_id="L-3", note=""),
        tool("update_lead", lead_id="L-99", note="x"),
        tool("update_lead", lead_id="7", status="booked"),
        event("call_to_log", call=CALLS_MADE[0]),
        event("call_to_log", call={"phone": "9876543210", "name": "Priya", "direction": "outgoing", "at": "2026-12-08T10:29:00", "seconds": 30}),
        event("call_to_log", call={"phone": "9000090000", "direction": "missed", "at": "2026-12-08 10:30"}),
        event("call_to_log", call={"at": "2026-12-08"}),
        event("call_to_log", call={"at": "2026-12-07T09:00:00Z", "name": "Only a name", "direction": "outgoing", "seconds": 89.9}),
        tool("recent_calls"),
        tool("log_call", note="With the latest."),
        event("calls_loaded", calls=[CALLS_MADE[2], CALLS_MADE[0]]),
        tool("add_caller"),
        event("calls_loaded", calls=[{"phone": "9988776655", "seconds": 0}]),
        tool("go_to", screen="leads"),
        tool("log_call", note="A call without a direction."),
        tool("recent_calls", missed_only=True),
        tool("add_caller"),
        event("calls_loaded", calls=[{"phone": "9000090000"}, {"direction": "incoming"}]),
        tool("add_caller"),
        tool("recent_calls"),
        event("calls_loaded", calls=[{}]),
        tool("add_caller"),
        LOOK,
    ),
    # The day.
    call(
        event("records_loaded", leads=[], properties=[]),
        tool("briefing"),
        tool("find_leads"),
        LOOK,
        event("calls_loaded", allowed=False),
        tool("briefing"),
        event("calls_loaded", calls=CALLS_MADE[2:4]),
        tool("briefing"),
        event(
            "records_loaded",
            leads=[
                {"id": f"L-{n}", "name": f"Lead {n}", "phone": f"98111222{n:02}", "status": status, "follow_up": day}
                for n, (status, day) in enumerate(
                    [(s, d) for d in ("2026-12-07", "2026-12-08", "2026-11-01", "2026-12-09") for s in ("site_visit_scheduled", "new", "booked", "lost", None)] * 3
                )
            ],
            properties=[],
        ),
        event("calls_loaded", calls=CALLS_MADE),
        tool("briefing"),
        LOOK,
        tool("find_leads"),
    ),
    # The language of the call.
    call(
        LOADED,
        say("Okay show leads.", reply("Which?"), language="en-IN"),
        say("Haan theek.", reply("Go on."), language="hi"),
        say("Okay.", reply("Go on."), language="en"),
        say("Achha dikhao.", reply("जी।"), language="hi"),
        say("Okay fine.", reply("जी।"), language="en"),
        say("Theek hai.", reply("जी।"), language="hi-IN"),
        say("Okay done.", reply("जी।"), language="en"),
        say("Open Arjun.", reply("Opening."), language="en"),
        say("Haan theek.", reply("Go on."), language="hi"),
        say("Okay now then.", reply("Go on."), language="en"),
        say("Haan theek.", reply("Go on."), language="hi"),
        say("Isko shanivaar ko le.", Reply(calls=(("go_to", {"screen": "leads"}),)), language="HI"),
        say("Now switch back please.", reply("Sure."), language="en-US"),
        say("இதை எனக்கு காட்டு இப்போது.", reply("Sorry?"), language="ta"),
        say("One with no language tag.", reply("Yes?")),
        say("Haan theek.", reply("Go on."), language="hi"),
        say("Hm hm hm.", reply("Yes?"), language="ta"),
        say("Theek hai.", reply("जी।"), language="hi_IN"),
        say("Theek hai.", reply("जी।"), language="hi-"),
    ),
    # The end, and what is not one.
    call(
        LOADED,
        say("What is that?", Reply(calls=(("end_call", {}),))),
        say("I’m done.", Reply(calls=(("end_call", {}),))),
        say("Okay bye.", Reply("Bye now.", calls=(("end_call", {}),))),
        say("That's it for Rahul, open Sneha.", Reply(calls=(("end_call", {}),))),
        say("कॉल काट दो", Reply(calls=(("end_call", {}),))),
    ),
]  # fmt: skip


# ─── Data and pure functions ─────────────────────────────────────────────────

PLACES = """Whitefield Whitehall Bellandur Koramangala Indiranagar Jayanagar Marathahalli Hebbal Yelahanka
Sarjapur Electronic Malleshwaram Rajajinagar Banashankari Basavanagudi Baner Aundh Kothrud Hinjewadi Wakad
Kharadi Viman Hadapsar Magarpatta Pimpri Chinchwad Andheri Bandra Borivali Kandivali Malad Goregaon Powai
Mulund Thane Vashi Kharghar Panvel Chembur Ghatkopar Gachibowli Kondapur Madhapur Kukatpally Miyapur
Manikonda Banjara Jubilee Secunderabad Uppal Adyar Velachery Tambaram Porur Anna Mylapore Sholinganallur
Dwarka Rohini Saket Gurugram Noida Ghaziabad Faridabad Indirapuram Vaishali Janakpuri Rajarhat Newtown
Ballygunge Behala Dumdum Howrah Bopal Satellite Vastrapur Maninagar Navrangpura Priya Sharma Arjun Nair
Sneha Kulkarni Rahul Desai Farah Khan Mehta Verma Iyer Reddy Chatterjee Mukherjee Banerjee Subramanian
Krishnamurthy Venkatesh Raghunathan""".split()
RANDOM = random.Random(20261208)


def misheard(word: str) -> str:
    letters = list(word.lower())
    for _ in range(RANDOM.randint(1, 4)):
        at = RANDOM.randrange(len(letters) + 1)
        what = RANDOM.randrange(4)
        if what == 0:
            letters.insert(at, RANDOM.choices("aeiouhlnrstdkmyé")[0])
        elif at < len(letters) and len(letters) > 1:
            if what == 1:
                letters.pop(at)
            elif what == 2:
                letters[at] = RANDOM.choices("aeiouhlnrstdkmy")[0]
            elif at:
                letters[at - 1], letters[at] = letters[at], letters[at - 1]
    return "".join(letters)


def text(alphabet: str, longest: int, shortest: int = 0) -> str:
    return "".join(RANDOM.choices(alphabet, k=RANDOM.randint(shortest, longest)))


def closest_words() -> dict[str, Any]:
    known = sorted({p.lower() for p in PLACES})
    said = sorted({misheard(p) for p in PLACES for _ in range(45)})

    def near(word: str, words: list[str]) -> str:
        found = difflib.get_close_matches(word, words, n=1, cutoff=rec._NEAR)
        return found[0] if found else "-"

    small = []
    for _ in range(2000):
        words = [text("abc", 9, 1) for _ in range(6)]
        small.append(" ".join([near(words[0], words[1:]), *words]))
    # The letters in equal blocks, with texts long enough for difflib to drop the common
    # ones, and in another alphabet.
    blocks = []
    pairs = [(text("ab", 12), text("ab", 12)) for _ in range(2000)]
    pairs += [(text("abcdefgh", 60), text("abcdefgh", 230, 190)) for _ in range(60)]
    pairs += [(text("abcdefghijklmnopqrstuvwxyzकखगघ" * 6 + "éüß" * 1, 230, 100), text("abcdefghijklmnopqrstuvwxyzकखगघéüß" * 6, 260, 199)) for _ in range(60)]
    pairs += [(text("कखगघा", 12), text("कखगघा", 12)) for _ in range(300)]
    for a, b in pairs:
        match = difflib.SequenceMatcher(None, a, b)
        blocks.append(f"{a}|{b}|{sum(m.size for m in match.get_matching_blocks())}")
    return {
        "known": " ".join(known),
        "said": [f"{w} {near(w, known)}" for w in said],
        "small": small,
        "blocks": blocks,
    }  # fmt: skip


def maybe(values: Any) -> Any:
    return RANDOM.choices([*values, None])[0]


def a_lead() -> dict[str, Any]:
    r = {
        "name": maybe(["Priya", "arjun nair", "Zoya", "", "Élan"]),
        "phone": maybe(["9876543210", "+91 98765 43210", "0987654321", "12", "", "९८७६५४३२१०", "6९८७६५४३२१"]),
        "status": maybe(rec.choices(rec.LeadStatus)),
        "source": maybe(rec.choices(rec.Source)),
        "deal": maybe(["buy", "rent"]),
        "property_type": maybe(["apartment", "villa"]),
        "bhk": maybe(["2bhk", "3bhk"]),
        "city": maybe(["pune", "delhi_ncr"]),
        "localities": maybe(["Baner", "Baner, AUNDH ", ", ,", "Kothrud,Wakad", "\x1cAundh\x1c"]),
        "budget_min": maybe([0, 30000, 5000000, 9999999, 99999]),
        "budget_max": maybe([0, 40000, 6000000, 12345678, 100000]),
        "possession": maybe(["ready", "under_construction", "any", ""]),
        "follow_up": maybe(["2026-12-08", "2026-12-01", "2027-01-01", ""]),
        "notes": maybe(["Wants a garden, 4 bedrooms", "call 98"]),
    }  # fmt: skip
    return {k: v for k, v in r.items() if v is not None or RANDOM.random() < 0.3}


def a_property() -> dict[str, Any]:
    r = {
        "listing": maybe(["sale", "rent", "sale", "rent"]),
        "property_type": maybe(["apartment", "villa"]),
        "bhk": maybe(["2bhk", "3bhk"]),
        "project": maybe(["Palm Meadows", ""]),
        "city": maybe(["pune", "delhi_ncr"]),
        "locality": maybe(["Baner", "Aundh", "Kothrud", "WAKAD"]),
        "carpet_area": maybe([0, 900, 1180]),
        "price": maybe([0, 5500000, 6600000, 4500000, 12000000]),
        "rent": maybe([0, 27000, 44000, 44001, 35000]),
        "possession": maybe(["ready", "under_construction"]),
        "amenities": maybe([[], ["lift"], ["lift", "gym"]]),
        "owner_name": maybe(["K. Rao"]),
        "owner_phone": maybe(["9845098450", "12", ""]),
        "rera": maybe(["PRM/KA/1251"]),
        "status": maybe(["available", "available", "available", "sold"]),
    }
    return {k: v for k, v in r.items() if v is not None or RANDOM.random() < 0.3}


def a_query(**values: Any) -> dict[str, Any]:
    return {k: v for k, v in values.items() if v is not None and RANDOM.random() < 0.35}


def searches() -> dict[str, Any]:
    leads = {f"L-{i}": a_lead() for i in range(90)}
    props = {f"P-{i}": a_property() for i in range(160)}
    words = ["priya", "Arjun", "banner", "aundh baner", "4321", "987", "1251", "rao", "garden", "gardan", "Kothrood", "aundg", "wakd", "É", "98450 98450"]  # fmt: skip
    found = []
    for _ in range(300):
        q = a_query(text=maybe(words), status=maybe(["new", "lost"]), city=maybe(["pune", "delhi_ncr"]), deal=maybe(["buy", "rent"]), bhk=maybe(["2bhk"]), property_type=maybe(["villa"]), source=maybe(["housing", "referral"]), follow_up_by=maybe(["2026-12-08", "2026-12-05"]))  # fmt: skip
        found.append(["lead", json.dumps(q), " ".join(rec.find_leads(leads, rec.LeadQuery(**q)))])  # fmt: skip
        q = a_query(text=maybe(words), listing=maybe(["sale", "rent"]), property_type=maybe(["villa"]), bhk=maybe(["2bhk"]), city=maybe(["pune"]), status=maybe(["available", "sold"]), furnishing=maybe(["unfurnished"]), min_amount=maybe([0, 30000, 5500000]), max_amount=maybe([0, 44000, 6600000]), amenities=maybe([[], ["lift"], ["gym", "lift"]]))  # fmt: skip
        found.append(["property", json.dumps(q), " ".join(rec.find_properties(props, rec.PropertyQuery(**q)))])  # fmt: skip

    def lines(kind: rec.Kind, book: dict[str, dict[str, Any]]) -> list[list[str]]:
        """A record as JSON text, which keeps the file short, and how it is said."""
        return [
            [
                json.dumps(r | {"id": i}, ensure_ascii=False),
                f"{rec.title(kind, r)} | {rec.summary(kind, r)} | {rec.problems(kind, r)}",
            ]
            for i, r in book.items()
        ]

    return {
        "leads": lines("lead", leads),
        "properties": lines("property", props),
        "found": found,
        "matches": [" ".join(rec.matches_for(r, props)) for r in leads.values()],
    }


GOODBYES = [
    *("bye", "goodbye", "Good Night.", "see you", "talk later", "talk to you later", "gotta go"),
    *("got to go", "have to go", "need to go", "im done", "i'm done", "i’m done", "thats all"),
    *("that's all", "that's it", "end call", "end the call", "end this call", "end that call"),
    *("hang up", "disconnect", "disconnected", "alvida", "call kaat do", "call band karo"),
    *("call band", "बाय", "ठीक है बाय", "अलविदा", "बस इतना ही", "कॉल काट दो", "कॉल बंद करो", "कॉल"),
    *("byeबाय", "कbye", "éBYE", "bye_", "_bye", "1bye", "bye\n", "x-bye-x", "Rahul Byer", "abye", ""),
    *("the call is\nend call", "TALK TO YOU LATER!", "²bye", "bye²", "bye bye", "ok", "।bye।"),
]
TIMES = [
    *("2026-12-08T10:42:00", "2026-12-08", "2026-12-07T18:05:59.999", "2026-12-09T00:00:00"),
    *("2026-12-07T23:59:00+05:30", "2026-12-08T00:00:00Z", "2026-12-06T10:00", "2026-13-01"),
    *("2026-12-08 07:08:09", "", None, "yesterday", "2025-02-28T01:02:03.123456", "2026-02-30T10:00"),
]  # fmt: skip


def said() -> dict[str, Any]:
    amounts = [0, 1, 999, 1000, 99999, 100000, 100499, 100500, 105000, 1000000, 1234567, 9999999]
    amounts += [9994999, 10000000, 10050000, 12500000, 125000000, 1234567890, -5, -5000, -500000]
    amounts += [RANDOM.randrange(10 ** RANDOM.randint(3, 11)) for _ in range(300)]
    numbers = ["", "98765", "+91 98765 43210", "919876543210", "09876543210", "00987654321", "098765432101", "x"]
    numbers += ["९१9876543210", "०9876543210", "98 7६5-43210", "9198765432101", "1234567890"]
    return {
        "amounts": [f"{a} {rec.rupees(a)}" for a in amounts],
        "mobiles": {n: [rec.mobile(n), brain._spaced(rec.mobile(n)), brain._spaced(n)] for n in numbers},
        "goodbyes": {t: bool(brain._GOODBYE.search(t)) for t in GOODBYES},
        "times": [[t, brain._when(t), brain._short_date(t)] for t in TIMES],
        "durations": [brain._duration(s) for s in range(0, 700, 5)],
    }  # fmt: skip


# ─── The session route ───────────────────────────────────────────────────────

MINT = {"key": "pk_test_not_a_key", "agent_id": "agent-1", "connect_url": "http://voqalize/connect", "origin": "https://app.example"}  # fmt: skip
PATH = "/realty_crm/session"
SESSION = '{"session_id": "s-1", "webrtc_url": "https://x/?a=1&b=<2>", "n": [1, 2.5, null, true], "é": "ज"}'


def ask(method: str = "POST", path: str = PATH, headers: Any = (), body: str = "") -> dict[str, Any]:
    return {"method": method, "path": path, "headers": list(headers), "body": body}


def hop(*values: str) -> list[list[str]]:
    return [["X-Forwarded-For", v] for v in values]


def mint(**changes: Any) -> str:
    return json.dumps({k: v for k, v in (MINT | changes).items() if v is not ...})


#: The environment, what Voqalize answers (None: nobody is there), and the requests of the app.
ROUTE: list[tuple[str | None, tuple[int, str] | None, list[dict[str, Any]]]] = [
    *((env, (200, SESSION), [ask()]) for env in [
        None, "", " \n", "not json", "{", "{} {}", "{}", "[]", "[1]", "null", "5", '"text"', "true",
        mint(key=...), mint(agent_id=...), mint(connect_url=...), mint(key=""), mint(agent_id=None),
        mint(key=5), mint(connect_url=["x"]), mint(origin=...), mint(origin=""), mint(origin=None),
        mint(origin=5), mint(origin=0), mint(more="x"), f"\n {mint()}\t", mint(agent_id="a<&>é\"b"),
        mint(connect_url="ftp://voqalize/connect"), mint(connect_url="voqalize"), mint(connect_url="http://[bad"),
        mint(key="line\nbreak"), mint(connect_url="http://voqalize/connect?a=b"),
    ]),
    *((mint(), answer, [ask()]) for answer in [
        None, (200, "{}"), (200, "[]"), (200, "null"), (200, '"s"'), (200, ""), (200, "<html>"),
        (200, '{"session_id": 5}'), (200, '{"a": "\\u00e9\\/", "session_id": null}'), (201, SESSION),
        (302, SESSION), (307, "moved"), (400, '{"error": "bad"}'), (401, "[1, 2]"), (403, '{"error": "forbidden"}'),
        (404, "null"), (429, '{"error":  "slow"}'), (500, "<html>"), (500, ""), (503, '{"error": "down"}'),
    ]),
    (None, (200, SESSION), [ask(m, p) for m in ("POST", "GET", "HEAD", "PUT", "DELETE", "OPTIONS", "PATCH")
        for p in (PATH, PATH + "/")]),
    (mint(), (200, SESSION), [ask(path=p) for p in (
        PATH + "?a=b", PATH + "/?a=b&c=%20d", PATH + "/x", PATH + "s", "/realty_crm/Session", "/realty_crm/",
        "/realty_crm", "/realty_crm/other/", "/realty_crm/sess%69on", PATH + "%2F", PATH + "/?")]),
    (mint(), (200, SESSION), [ask(body=b, headers=[["Content-Type", t]]) for b, t in (
        ('{"agent_id": "other"}', "application/json"), ("{", "application/json"), ("a=b", "text/plain"))]),
    # The seventh in a minute is held back, whoever the client says it is; another caller is not.
    (mint(), (200, SESSION), [ask(headers=hop("203.0.113.1"))] * 3
        + [ask(headers=hop(f"10.0.0.{n}, 203.0.113.1 ")) for n in range(3)]
        + [ask(headers=hop(h)) for h in ("10.0.0.9,203.0.113.1", "203.0.113.1, ,", "203.0.113.2", "203.0.113.1, 203.0.113.2")]
        + [ask(headers=hop("203.0.113.1", "203.0.113.3")), ask(headers=hop("203.0.113.3", "203.0.113.1"))]
        + [ask("GET", headers=hop("203.0.113.1"))]),
    (mint(), (200, SESSION), [ask()] * 5 + [ask(headers=hop(" , "))] + [ask()] * 2 + [ask(headers=hop("a"))]),
    # A refusal counts, and so does a request that finds nobody there.
    (mint(), (403, "{}"), [ask()] * 7),
    (mint(), None, [ask()] * 7),
    (None, None, [ask()] * 8),
]  # fmt: skip


class Voqalize(http.server.BaseHTTPRequestHandler):
    """``sessions.connect``, with the answer of the case under way."""

    answer: tuple[int, str] = (200, "{}")
    asked: list[dict[str, Any]] = []  # noqa: RUF012

    def do_POST(self) -> None:
        body = self.rfile.read(int(self.headers.get("Content-Length", 0))).decode()
        self.asked.append(
            {
                "path": self.path,
                "authorization": self.headers.get("Authorization") or "",
                "origin": self.headers.get("Origin") or "",
                "content_type": self.headers.get("Content-Type") or "",
                "body": json.loads(body),
            }
        )
        status, text = self.answer
        self.send_response(status)
        if 300 <= status < 400:
            self.send_header("Location", "/elsewhere")
        self.send_header("Content-Length", str(len(text.encode())))
        self.end_headers()
        self.wfile.write(text.encode())

    def log_message(self, format: str, *args: Any) -> None:
        pass


def route() -> list[dict[str, Any]]:
    """What the real route answers, asking a real server."""
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Voqalize)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    nobody = http.server.HTTPServer(("127.0.0.1", 0), Voqalize)
    nobody.server_close()
    app = FastAPI()
    app.include_router(routes.router)
    out = []
    for env, answer, asks in ROUTE:
        routes._limit = routes.CallerLimit(routes.PER_CALLER, routes.WINDOW_S)
        client = TestClient(app, raise_server_exceptions=False, follow_redirects=False)
        port = (server if answer else nobody).server_address[1]
        if env is None:
            os.environ.pop("REALTY_CRM_MINT", None)
        else:
            os.environ["REALTY_CRM_MINT"] = env.replace("//voqalize", f"//127.0.0.1:{port}")
        Voqalize.asked = []
        if answer:
            Voqalize.answer = answer
        answers = []
        for a in asks:
            headers = [(k, v) for k, v in a["headers"]]
            got = client.request(a["method"], a["path"], headers=headers, content=a["body"])
            answers.append(
                {
                    "status": got.status_code,
                    "headers": {
                        k: got.headers[k]
                        for k in ("content-type", "allow", "location", "retry-after")
                        if k in got.headers
                    },
                    "body": got.text,
                }
            )
        out.append({"env": env, "answer": answer, "asks": asks, "answers": answers, "asked": Voqalize.asked})  # fmt: skip
    os.environ.pop("REALTY_CRM_MINT", None)
    server.shutdown()
    server.server_close()
    return out


def tables() -> dict[str, Any]:
    assert NOW == "2026-12-08T05:00:00+00:00"
    return {
        "closest": closest_words(),
        "searches": searches(),
        "said": said(),
        "route": route(),
    }
