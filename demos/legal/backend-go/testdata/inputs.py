"""What the legal brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import random
from typing import Any

from pytable import Step, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.legal import brain, content
from voqalize_demos.testing import reply_and_call

CLAUSES = [c["id"] for c in content.CLAUSES]


def scroll(clause_id: str) -> Step:
    """The lawyer scrolls to a clause."""
    return message("ui-event", {"event": "clause_focused", "payload": {"clause_id": clause_id}})


def where() -> Step:
    """The model asks where the lawyer is, and a second request reads it."""
    return tool("get_reading_position")


REDLINE = {
    "original_excerpt": "TWO HUNDRED FIFTY THOUSAND DOLLARS ($250,000)",
    "proposed_text": "THE GREATER OF $2,000,000 OR “12 months' fees”",
    "rationale": "Below the $2M floor.",
}
JOB = {"label": "Check the cap", "kind": "finding", "summary": "Fails."}
ROUTE = {
    "title": "Liability cap",
    "summary": "Under our floor.",
    "recommendation": "Do not sign.",
    "routed_to": "General Counsel",
}
OUTCOMES = {
    "finding": {"finding_value": "$250,000 flat", "finding_flag": "risk"},
    "precedent": {"precedent_deal": "TerraLogix", "precedent_resolution": "$1.75M"},
    "benchmark": {"benchmark_percentile": "15th percentile", "benchmark_note": "of 40"},
    "exposure": {
        "exposure_cap": "$250,000",
        "exposure_estimate": "$2,000,000",
        "exposure_gap": "$1.75M",
    },
    "search": {"search_scope": "3 of 4", "search_excerpt": "Order Form No. 1 is silent."},
    "research": {
        "research_finding": "none active",
        "research_source": "PACER",
        "research_flag": "ok",
    },
    "memo": {"memo_body": "TerraLogix took 15%; Meridian none."},
}

AMOUNTS: list[Any] = [
    -1, 0, -0.0, 0.1 + 0.2, 1e16, 1e22, 10**15, 5e-7, 1.005, " 2.50 ", "1e3", True, None,
    "$250,000", "250,000", "",
]  # fmt: skip

CALLS = [
    # Every tool, with what each may leave out.
    call(
        where(),
        *(tool("point_to_clause", clause_id=c, reason="here") for c in CLAUSES),
        tool("point_to_clause", clause_id="c8"),
        where(),
        tool("add_comment", clause_id="c2", text="Wants a co-marketing carve-out."),
        tool("add_comment", clause_id="c2", text=""),
        tool("propose_redline", clause_id="c8", **REDLINE),
        tool(
            "insert_clause",
            after_clause_id="c5",
            heading="Data Processing Addendum",
            proposed_text="Vendor shall …",
            rationale="None today.",
        ),
        tool("run_diligence", jobs=[JOB]),
        tool("run_diligence", jobs=[]),
        tool(
            "run_diligence",
            jobs=[
                {**JOB, "kind": kind, "detail": "Reading.", **outcome}
                for kind, outcome in OUTCOMES.items()
            ],
        ),
        tool(
            "run_diligence",
            jobs=[{**JOB, "finding_flag": flag} for flag in brain.Flag.__args__]
            + [{**JOB, "finding_flag": None, "research_flag": None}],
        ),
        tool("route_for_approval", **ROUTE),
        tool("route_for_approval", **ROUTE, amount=1750000, lines=["One.", "Two."]),
        tool("route_for_approval", **ROUTE, amount=1750000.55, lines=[]),
        tool("route_for_approval", **ROUTE, amount="250000"),
        tool("extract_obligations", obligations=[]),
        tool(
            "extract_obligations",
            obligations=[
                {"clause_id": "c2", "label": "Non-renewal notice", "window": "90 days"},
                {
                    "clause_id": "c5",
                    "label": "Breach notice",
                    "window": "72 hours",
                    "note": "Vendor owes it.",
                },
            ],
        ),
        tool("summarize_session", headline="Done.", highlights=[]),
        tool("summarize_session", headline="Done.", highlights=["Cap."], open_items=["Fees."]),
        # Refused: what is told differs, that nothing is shown does not.
        tool("point_to_clause", clause_id="c11"),
        tool("point_to_clause", clause_id="c8", colour="red"),
        tool("add_comment", clause_id="c2"),
        tool("run_diligence", jobs=[{**JOB, "kind": "opinion"}]),
        where(),
    ),
    # Figures and lists a model writes in another way, and what is neither.
    call(
        *(tool("route_for_approval", **ROUTE, amount=amount) for amount in AMOUNTS),
        tool("route_for_approval", **ROUTE, lines=None),
        tool("route_for_approval", **ROUTE, lines="One."),
        tool("route_for_approval", **ROUTE, lines=["", "It's “one”\n", "ढ़ ढ़ é é"]),
        tool("route_for_approval", **{**ROUTE, "title": ""}),
        tool("route_for_approval", **{**ROUTE, "title": None}),
        tool("route_for_approval", **{**ROUTE, "title": 8}),
        tool("point_to_clause", clause_id="c10", reason=None),
        tool("point_to_clause", clause_id="C8"),
        tool("point_to_clause", clause_id=" c8"),
        tool("point_to_clause", clause_id=8),
        where(),
        tool("extract_obligations", obligations=[{"clause_id": "c0", "label": "", "window": ""}]),
        tool("extract_obligations", obligations=None),
        tool("run_diligence", jobs=[{**JOB, "finding_flag": ""}]),
        tool("run_diligence", jobs=[{**JOB, "detail": None}]),
        tool("summarize_session", headline="", highlights=[""], open_items=None),
    ),
    # A scroll to the clause that a call has left, and a refused call that moves nothing.
    call(
        tool("point_to_clause", clause_id="c8"),
        scroll("c2"),
        scroll("c8"),
        tool("point_to_clause", clause_id="c11"),
        scroll("c8"),
        where(),
        tool("point_to_clause", clause_id="c8"),
        scroll("c8"),
        say("Thanks."),
        redial(),
        scroll("c8"),
        where(),
    ),
    # Where the lawyer is reading, from both sides.
    call(
        scroll("c2"),
        where(),
        scroll("c2"),
        say("And this?", reply_and_call("One sec.", "get_reading_position")),
        scroll("c3"),
        scroll("c4"),
        scroll("c3"),
        where(),
        tool("point_to_clause", clause_id="c8"),
        scroll("c8"),
        where(),
        scroll("c9"),
        tool("point_to_clause", clause_id="c9"),
        idle(1),
        idle(4),
    ),
    # What is no news: a clause the agreement does not have, and what is no such event.
    call(
        scroll("c1"),
        scroll("c99"),
        scroll(""),
        scroll("C2"),
        message("ui-event", {"event": "clause_focused", "payload": {}}),
        message("ui-event", {"event": "clause_focused"}),
        message("ui-event", {"event": "clause_focused", "payload": {"clause_id": 2}}),
        message("ui-event", {"event": "clause_focused", "payload": {"clause_id": None}}),
        message("ui-event", {"event": "clause_focused", "payload": {"clause_id": "c2", "x": 1}}),
        message("ui-event", {"event": "document_opened", "payload": {"clause_id": "c2"}}),
        message("client-message", {"t": "clause_focused", "d": {"clause_id": "c5"}}),
        where(),
        say("Thanks."),  # pytable reads a tool's results from the next request
        redial(),
        where(),
        init={"clause_id": "c4", "language": "hi"},
    ),
]


def tables() -> dict[str, Any]:
    """The rest of the matter is in the prompt."""
    return {"clauses": CLAUSES}


def edges() -> dict[str, list[Any]]:
    """Which clause a page's word for one is, by its number."""
    words = [*(f"c{n}" for n in range(12)), *texts(random.Random(7), CLAUSES, 700)]
    return {"clause": [[w, content.CLAUSES_BY_ID.get(w, {}).get("number", "")] for w in words]}
