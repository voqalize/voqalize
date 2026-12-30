"""What the ethics brain is asked, for ``python.json`` (see demos/bin/pytable.py)."""

from __future__ import annotations

import json
import random
from typing import Any

from pytable import Call, Step, call, idle, message, redial, say, texts, tool
from voqalize_demos._loaded.ethics import brain, intake
from voqalize_demos.testing import Reply


def event(name: str, payload: dict[str, Any]) -> Step:
    return message("ui-event", {"event": name, "payload": payload})


def changed(name: str, by: str | None = "visitor", /, **data: Any) -> Step:
    """The page reports a change of its state."""
    who = {"by": by} if by else {}
    return event("stage_event", {"name": name, **who, "data": data})


def edit(field: str, /, **data: Any) -> Step:
    """The caller answers a field by hand."""
    return changed("intake.changed", field=field, label="?", **data)


def answered(ref: int, move: str, outcome: str, **more: Any) -> Step:
    """The page says what became of the brain's ref-th move."""
    return event("stage_result", {"call_ref": f"c{ref}", "move": move, "outcome": outcome, **more})


def toggle(language: str) -> Step:
    return event("language_requested", {"language": language})


def heard(text: str, name: str, /, **fields: Any) -> Step:
    """A tool, after the caller said ``text``."""
    return say(text, Reply(calls=((name, fields),)))


def spoken(text: str, *calls: tuple[str, dict[str, Any]]) -> Step:
    """The model speaks and calls tools in one reply."""
    return say("Go on.", Reply(text, calls=calls))


HM = say("Hm.")
READ = tool("read_report")
HINDI: dict[str, Any] = {"lang": "hi"}
BEGIN = ("ethics", "danger", "service", "hr")

#: A bribery report with every required answer.
BRIBERY: dict[str, Any] = {
    "description": "The buyer takes money.",
    "category": "bribery",
    "relationship": "vendor",
    "anonymity": "anonymous",
    "brib_direction": "employee_received",
    "brib_official": "no",
    "brib_form": ["cash"],
    "when": {"kind": "period", "start": "2026-09"},
    "where": {"unit_code": "FAC-PNY"},
    "people": [{"kind": "subject", "role": "buyer"}],
    "how_known": "saw",
    "reported_before": "no",
}


def tab(track: str, answers: Any, **more: Any) -> dict[str, Any]:
    """The init of a tab whose workspace is open."""
    return {"intake": {"track": track, "answers": answers}, **more}


REVIEW: dict[str, Any] = {
    "title": "Money taken by a buyer",
    "summary": "A vendor reports a buyer.",
    "timeline": ["2026-09 | It began"],
    "triage": ["Specific."],
    "next_steps": ["Read the invoices."],
    "questions": ["Since when?"],
    "short_version": "  You told me that a buyer takes ₹8 to 12 lakh. {show: review} ",
}


def fields_of(step: str) -> list[str]:
    return [f for f, spec in intake.FIELDS.items() if spec["step"] == step]


CALLS: list[Call] = [
    # Nothing is open yet: every tool says so, or what it is for.
    call(
        tool("set_category", category="posh"),
        tool("choose", field="relationship", options=["customer"]),
        tool("write", field="description", text="x"),
        tool("set_number", field="brib_amount", value=5),
        tool("set_when", kind="unsure"),
        tool("set_place", place="Peenya"),
        tool("add_person", kind="subject", role="manager"),
        tool("no_one_else"),
        tool("set_anonymity", mode="named"),
        tool("go_to_step", step="when"),
        tool("describe_evidence", text="a photo"),
        tool("skip", step="when"),
        tool("review", **REVIEW),
        tool("close_noted", summary="x"),
        READ,
        tool("begin"),
        tool("begin", track="party"),
        tool("no_one_else", extra=1),
        idle(1),
        HM,
    ),
    # Each track, with what may come along, in both languages. A call costs the file a whole
    # prompt, so there are few of them, and long; but LogsNoWords gives one only so long.
    *(
        call(
            *(
                step
                for track in tracks
                for step in (
                    tool("begin", track=track),
                    HM,
                    tool("begin", track=track, description="They hit him.", category="harassment"),
                    tool(
                        "begin",
                        track=track,
                        description="",
                        category="fraud",
                        issue_types=["theft", "nepotism", "x"],
                        kind="delayed",
                    ),
                    tool("begin", track=track, kind="salary"),
                    tool("begin", track=track, kind=""),
                    READ,
                    *(tool("begin", track=other) for other in BEGIN),
                    spoken("One moment.", ("begin", {"track": track})),
                    HM,
                )
            ),
            init=init,
        )
        for init in ({}, HINDI)
        for tracks in (BEGIN[:2], BEGIN[2:])
    ),
    # Every field, as each kind of answer, under the category that has it.
    *(
        call(
            *(
                step
                for c in intake.GRAPH["categories"][first : first + 3]
                for step in (
                    tool("begin", track="ethics"),
                    tool("choose", field=c["questions"][0], options=["x"]),
                    tool("set_category", category=c["id"], issue_types=c["issue_types"]),
                    *(
                        step
                        for f in c["questions"]
                        for step in (
                            tool("choose", field=f, options=[o["id"] for o in intake.options(f)]),
                            tool("choose", field=f, options=["nothing"]),
                            tool("write", field=f, text=" Some words "),
                            tool("set_number", field=f, value=1250000),
                        )
                    ),
                    READ,
                    tool("set_category", category=c["id"]),
                    tool("set_category", category="coi", issue_types=["theft", "nepotism"]),
                    READ,
                )
            ),
        )
        for first in range(0, 11, 3)
    ),
    # A concern's common steps.
    call(
        tool("begin", track="ethics"),
        tool("write", field="description", text=" He took it. ", mode="append"),
        tool("write", field="description", text="took it", mode="append"),
        tool("write", field="description", text="And again.", mode="append"),
        tool("write", field="description", text="", mode="append"),
        tool("write", field="description", text="Long " * 30),
        tool("write", field="description", text=" "),
        tool("write", field="description", text="x", mode="prepend"),
        tool("write", field="it's", text="x"),
        tool("write", field="when", text="x"),
        tool("write", field="reported_outcome", text="x"),
        tool("write", field="order_ref", text="x"),
        tool("choose", field="relationship", options=["customer", "vendor"]),
        tool("choose", field="relationship", options=["customer", "x"]),
        tool("choose", field="relationship", options=[]),
        tool("choose", field="anonymity", options=["named"]),
        tool("choose", field="category", options=["posh"]),
        *(
            tool("choose", field="reported_before", options=[o["id"]])
            for o in intake.options("reported_before")
        ),
        tool("choose", field="reported_before", options=["hr"]),
        READ,
        tool("write", field="reported_outcome", text="Nothing."),
        READ,
        tool("set_when", kind="period", start="2026-09", end="2026-11", note="around Diwali"),
        tool("set_when", kind="ongoing", start=""),
        tool("set_when", kind="someday"),
        READ,
        *(
            tool("set_place", **{"place": "", "note": None, **place})
            for place in (
                {"place": "the Peenya factory", "pin": "560058", "note": "line 4"},
                {"place": "ST-BLR-07"},
                {"place": "st blr 07", "city": "Pune", "note": ""},
                {"place": "a store in Bangalore"},
                {"place": "a store in Bangalore", "city": "Mysuru", "note": "trial room"},
                {"place": "the store"},
                {"place": "the moon"},
                {"place": " "},
                {"city": "Pune"},
                {"city": "", "note": ""},
                {"place": "Peenya", "field": "store"},
                {"place": "Peenya", "field": "home"},
            )
        ),
        READ,
        tool("add_person", kind="subject", role="line supervisor", unit="Peenya factory"),
        tool("add_person", kind="witness", role="line supervisor", name="Ravi", note="saw it"),
        tool("add_person", kind="witness", role="line supervisor", name="", note="", unit="store"),
        tool("add_person", kind="affected", role="line supervisor", name="Ravi", unit=""),
        tool("no_one_else"),
        READ,
        tool("set_anonymity", mode="named"),
        HM,
        idle(1),
        idle(2),
        changed("contact.changed", label="typed their contact"),
        HM,
        changed("contact.changed", label="cleared their contact"),
        changed("contact.changed"),
        tool("set_anonymity", mode="confidential"),
        HM,
        tool("set_anonymity", mode="anonymous"),
        HM,
        tool("set_anonymity", mode="hidden"),
        *(tool("go_to_step", step=s) for s in ("evidence", "when", "review", "store", "x")),
        spoken("", ("go_to_step", {"step": "evidence"})),
        idle(1),
        idle(1),
        tool("describe_evidence", text="  "),
        tool("describe_evidence", text=" A photo on my phone. "),
        READ,
        tool("review", **REVIEW),
        HM,
    ),
    call(
        tool("begin", track="danger", description="A fire."),
        tool("no_one_else"),
        tool("add_person", kind="subject", role="guard"),
        tool("no_one_else"),
        READ,
        tool("go_to_step", step="evidence"),
        say("Hm.", Reply("Did you ask them?")),
        tool("go_to_step", step="evidence"),
    ),
    # Every step skipped, answered or not.
    *(
        call(
            tool("begin", track=track, category=category),
            *(tool("skip", step=f) for f in intake.FIELDS),
            READ,
            tool("write", field="description", text="Now I know."),
            tool("set_category", category="conduct"),
            tool("set_anonymity", mode="named"),
            READ,
            *(tool("skip", step=f) for f in ("description", "conduct_kind", "anonymity", "nope")),
            READ,
        )
        for track, category in (
            ("ethics", "posh"),
            ("danger", "safety"),
            ("ethics", "labour"),
            ("ethics", "harassment"),
            ("ethics", "data"),
            ("ethics", None),
        )
    ),
    call(tool("begin", track="service"), tool("skip", step="service_kind"), READ),
    # Amounts, as said and as the model took them.
    call(
        tool("begin", track="ethics", category="bribery"),
        heard("It was dedh lakh.", "set_number", field="brib_amount", value=15),
        heard("Around 15k.", "set_number", field="brib_amount", value=15, approx=False),
        say("Yes."),
        heard("Really.", "set_number", field="brib_amount", value=2),
        heard("I think so.", "set_number", field="brib_amount", value=2),
        heard("₹8 to 12 lakh", "set_number", field="brib_amount", value=1200000),
        heard("दो करोड़ रुपये", "set_number", field="brib_amount", value=2),
        tool("set_number", field="brib_amount", value=-1500),
        tool("set_number", field="brib_amount", value="many"),
        READ,
        spoken("₹1.25 to 1.5 crore, 8.65-9.4%, or ₹8 to 12 lakh, right?"),
        say("Go on.", Reply(chunks=("₹1.2", "5 cr", "ore to ", "₹5", "L, 5L."))),
    ),
    # Said aloud: a phone number, an email.
    call(
        *(
            step
            for text in (
                "Call me on 98765 43210.",
                "It's 98-76-54-32-10, dedh lakh.",
                "98765 4321 and dedh lakh",
                "asha@inkwell.example",
                "asha at the rate something",
                "asha at Gmail dot com",
                "gmail dotted and dot common",
                "९८७६५४३२१०",
            )
            for step in (say(text), HM)
        ),
    ),
    # Service and HR.
    *(
        call(
            tool("begin", track=track, kind=kind),
            READ,
            tool("set_category", category="posh"),
            tool("review", **REVIEW),
            tool("choose", field=f"{track}_kind", options=[kind]),
            tool("write", field="order_ref", text="SUT-1"),
            tool("set_place", place="Indiranagar store", field="store"),
            tool("set_place", place="Peenya", field="hr_unit"),
            spoken("", ("close_noted", {"summary": "Late.", "order_ref": order})),
            tool("close_noted", summary="Late."),
            tool("begin", track="ethics"),
            tool("go_to_step", step="noted"),
            READ,
            idle(1),
            changed("case.noted", None, ref="CC-1", kind=track, label="CC-1"),
            HM,
            tool("begin", track="hr"),
            say("Bye.", Reply("Goodbye, take care.", calls=(("end_call", {}),))),
            init=init,
        )
        for init in ({}, HINDI)
        for track, kind, order in (
            ("service", "delayed", "SUT-442"),
            ("service", "store", ""),
            ("hr", "salary", None),
        )
    ),
    call(
        tool("begin", track="service", kind="exchange"),
        tool("set_place", place="Indiranagar store", field="store"),
        tool("go_to_step", step="service_kind"),
        tool("go_to_step", step="order_ref"),
        tool("write", field="order_ref", text="SUT-7"),
        spoken("I have noted it.", ("close_noted", {"summary": "Too small."})),
    ),
    # To the review, and the page's answer to it.
    *(
        call(
            say("Hm."),
            tool("review", **REVIEW),
            tool("skip", step="outcome"),
            *(tool("skip", step=f) for f in ("brib_amount", "brib_frequency", "brib_linked")),
            tool("go_to_step", step="evidence"),
            tool("go_to_step", step="when"),
            *(tool("skip", step=f) for f in ("evidence", "retaliation_fear")),
            HM,
            spoken("Noted.", ("write", {"field": "description", "text": "He asked for cash."})),
            spoken("Shall I? ", ("write", {"field": "description", "text": "He asked."})),
            tool("write", field="description", text="He asked for cash, twice."),
            tool("describe_evidence", text="Two photos"),
            tool("review", **REVIEW),
            READ,
            spoken("Fixed.", ("write", {"field": "brib_linked", "text": "PO 4"})),
            tool("write", field="brib_linked", text="PO 5"),
            tool(
                "review", **REVIEW | {"triage": ["There is Evidence."], "statements": ["He asked."]}
            ),
            tool("review", **REVIEW | {"triage": [], "statements": [], "short_version": "{ask}"}),
            idle(1),
            idle(2),
            changed("case.submitted", ref="SPK-24051", pin="481-290", kind="ethics", label="x"),
            idle(1),
            idle(2),
            HM,
            tool("review", **REVIEW),
            tool("begin", track="hr"),
            READ,
            init=tab("ethics", BRIBERY | {"anonymity": mode}, **init),
        )
        for init in ({}, HINDI)
        for mode in ("anonymous", "named")
    ),
    *(
        call(changed("case.submitted", by, **data), idle(1), HM, init=init)
        for init, by, data in (
            ({}, "visitor", {"ref": "a1 -b2\u20283", "pin": "", "label": "x"}),
            ({}, None, {"ref": "SPK-1234567", "pin": "12 34"}),
            (tab("danger", {}), "agent", {"ref": "-", "pin": "x"}),
            (tab("danger", {"category": "posh"}), "visitor", {}),
            (tab("ethics", {"category": "product"}), "visitor", {"ref": "٣٤", "pin": "٣٤٥٦"}),
            (tab("service", {}), "visitor", {"ref": "CC-1", "pin": "1"}),
        )
    ),
    # A category that only the page has: the report is ready, and has no priority.
    call(
        tool("review", **REVIEW),
        READ,
        init=tab("ethics", BRIBERY | {"category": "gossip"}),
    ),
    # What the caller does by hand.
    call(
        changed("screen.viewed", path="/speak-up", page="speakup"),
        changed("intake.opened", track="party"),
        changed("intake.opened", track="ethics"),
        HM,
        changed("intake.step_opened", step="evidence"),
        changed("intake.step_opened"),
        idle(1),
        edit("category", value="bribery", values=["kickbacks"]),
        HM,
        edit("category", value="fraud"),
        edit("category", values=["posh"]),
        edit("category", value="posh"),
        HM,
        edit("posh_nature", values=["physical", "verbal"]),
        edit("posh_nature", values=[]),
        edit("safe_now", value="no"),
        edit("description", value="Something."),
        edit("description", value=""),
        edit("description"),
        edit("when", value="unsure"),
        HM,
        edit("when", value="2026-10"),
        edit("where", value="FAC-PNY"),
        HM,
        edit("where", value="Pune"),
        edit("store", value="ST-BLR-07"),
        edit("hr_unit", value="Pune"),
        edit("people", value="none"),
        HM,
        edit("people", values=["none"]),
        edit("people", values=["x"]),
        edit("people", value="x"),
        edit("evidence_note", value="A photo"),
        HM,
        edit("evidence_note", value=""),
        edit(""),
        changed("intake.changed", "agent", field="outcome", value="An apology", label="?"),
        changed("intake.changed", None, field="brib_amount", value="1500000", label="?"),
        HM,
        changed("person.changed", count=2, label="two"),
        HM,
        tool("add_person", kind="witness", role="added on screen"),
        tool("add_person", kind="witness", role="guard"),
        changed("person.changed", count=1, label="one"),
        HM,
        changed("person.changed", count=0, label="none"),
        tool("no_one_else"),
        changed("person.changed", count=0, label="none"),
        HM,
        changed("person.changed", count=1, label="one"),
        HM,
        changed("person.changed", label="?"),
        changed("evidence.changed", names=["a.png", "b.pdf"], label="two files"),
        HM,
        tool("go_to_step", step="evidence"),
        idle(1),
        changed("evidence.changed", names=[], label="no file"),
        changed("evidence.changed", label="no file"),
        HM,
        idle(1),
        changed("case.exploded", why="?"),
        event("stage_hello", {"runtime": "1", "contract": 1}),
        event("confetti", {}),
        message("client-message", {"t": "x", "d": 1}),
        HM,
        READ,
    ),
    # A skipped step that the caller answers by hand after all.
    call(
        tool("begin", track="ethics"),
        tool("skip", step="relationship"),
        edit("relationship", value="customer"),
        tool("skip", step="outcome"),
        edit("outcome", value=""),
        READ,
    ),
    # Moves that did not land, and cues.
    call(
        tool("begin", track="ethics"),
        answered(1, "intake.begin", "applied", moved=True),
        event(
            "stage_progress", {"call_ref": "c1", "move": "intake.begin", "phase": "going", "ms": 9}
        ),
        answered(
            1,
            "intake.begin",
            "refused",
            refused=[
                {"arg": "track", "why": "no", "options": ["a", "b"]},
                {"arg": "x", "why": "why"},
            ],
        ),
        answered(1, "intake.begin", "refused"),
        tool("begin", track="ethics"),
        answered(2, "intake.begin", "undone"),
        tool("begin", track="ethics"),
        answered(3, "intake.begin", "failed", detail="it did not load"),
        tool("begin", track="ethics"),
        answered(4, "intake.begin", "unknown", detail=""),
        answered(5, "intake.begin", "splendid"),
        tool("begin", track="ethics"),
        answered(5, "intake.begin", "failed", moved=True),
        *(
            say("Hm.", Reply("{show: " + target + "} Here it is."))
            for target in ("when", "posh_role", "review", "pin", "submit", "reference", "danger")
        ),
        say("Hm.", Reply("{show: evidence} One. {show} Two. {show: a | b} {dance: x} And three.")),
        say("Hm.", Reply("{show: people}")),
        HM,
    ),
    # Languages.
    call(
        toggle("hi"),
        toggle("hi"),
        idle(1),
        toggle("fr"),
        toggle("Hindi"),
        toggle(""),
        event("language_requested", {}),
        idle(1),
        HM,
        toggle("hi"),
        toggle("en"),
        idle(1),
        HM,
        tool("set_language", language="hindi"),
        tool("begin", track="ethics"),
        tool("set_language", language="hindi"),
        spoken("ज़रूर, ₹1.5 lakh.", ("set_language", {"language": "english"})),
        tool("set_language", language="french"),
        tool("begin", track="ethics"),
    ),
    call(
        say("मुझे कुछ बताना है, डेढ़ लाख", Reply("जी, बताइए।")),
        say("In English please."),
        tool("begin", track="danger"),
        *(tool("skip", step=f) for f in intake.TRACKS["danger"]["steps"]),
        *(tool("go_to_step", step=f) for f in ("evidence", "category")),
    ),
    # How a call begins.
    *(
        call(HM, init=init)
        for init in (
            HINDI,
            {"language": " HINDI "},
            {"lang": "", "language": "hi"},
            {"lang": "fr", "language": "hi"},
            {"lang": 7, "intake": None},
            {"intake": []},
            {"intake": {}},
            {"intake": {"step": "evidence", "answers": {"outcome": "x"}}},
            tab("party", {"outcome": "x"}),
            tab("danger", ["x"]),
            tab("hr", {}, lang="hi"),
            tab(
                "ethics",
                {
                    "description": "नमस्ते " * 20,
                    "outcome": "x" * 80,
                    "brib_linked": "x" * 81,
                    "brib_amount": 1500000.5,
                    "fraud_amount": 0,
                    "odd": [None, True, 1.0, {"a": [], "b": 0, "c": {"d": "e"}}],
                    "empty": "",
                    "none": None,
                    "nothing": {},
                    "evidence": ["a.png"],
                    "people": [{"kind": "subject", "role": "boss", "name": None}],
                },
            ),
        )
    ),
    call(idle(1), idle(1), init=tab("ethics", {}) | {"intake": {"step": "evidence"}}),
    # A socket that drops, once in a call. After a second drop the Python brain sends its
    # moves to the socket of the first, and the page gets none; see redial_test.go.
    call(
        tool("begin", track="ethics", category="posh"),
        toggle("hi"),
        tool("skip", step="posh_role"),
        redial(),
        idle(1),
        tool("set_anonymity", mode="named"),
        READ,
        say("क्या?", Reply("जी।")),
        changed("contact.changed", label="typed their contact"),
        HM,
    ),
    call(
        redial(),
        HM,
        changed("case.submitted", ref="SPK-1", pin="123456", label="x"),
        init=tab("ethics", BRIBERY),
    ),
    call(
        changed("case.submitted", ref="SPK-1", pin="123456", label="x"),
        redial(),
        idle(1),
        init=tab("ethics", BRIBERY),
    ),
]


# ─── Pure functions ──────────────────────────────────────────────────────────

ODD: tuple[Any, ...] = (None, "", "x", [], ["x", 1], {}, {"kind": None}, {"kind": "x"}, True, 0)


def some_answer(rng: random.Random, field: str) -> Any:
    ids = [o["id"] for o in intake.options(field)]
    match intake.FIELDS[field]["step"]:
        case _ if rng.random() < 0.06:
            return rng.choice(ODD)
        case "choice" | "anonymity":
            return rng.choice(ids)
        case "multi":
            return rng.sample(ids, rng.randint(0, min(3, len(ids))))
        case "category":
            return rng.choice(list(intake.CATEGORIES))
        case "amount":
            return rng.choice([0, 15000, 999_999, 1_000_000, 1_000_000.5, 999_999.9, 20_000_000])
        case "number":
            return rng.choice([0, 1, 999, 1000, 1000.0, 5000])
        case "date":
            return rng.choice([{"kind": "unsure"}, {"kind": ""}, {"start": "2026"}, "2026"])
        case "place":
            return rng.choice([{"unit_code": "FAC-PNY"}, {"city": "Pune"}, {}])
        case "people":
            return rng.choice([[], [{"kind": "subject", "role": "boss"}]])
        case _:
            return "words"


def reports(count: int) -> list[str]:
    """Random reports, with what every rule makes of each, as JSON on one line."""
    rng = random.Random(41)
    out: list[str] = []
    for i in range(count):
        track = rng.choice(["ethics"] * 6 + ["danger", "danger", "service", "hr", None])
        answers: dict[str, Any] = {}
        if rng.random() < 0.95:
            answers["category"] = rng.choice(list(intake.CATEGORIES))
        steps = [*intake.visible_steps(track, answers), "reported_outcome", "evidence"]
        likely = (0.3, 0.8, 1.0)[i % 3]
        for field in steps:
            if field != "category" and rng.random() < likely:
                answers[field] = some_answer(rng, field)
        for field in rng.sample(list(intake.FIELDS), 2):
            answers[field] = some_answer(rng, field)
        if rng.random() < 0.2:
            answers["people_none"] = rng.choice([True, False])
        passed = rng.sample(steps, rng.randint(0, min(5, len(steps))))
        t = intake.triage(track, answers)
        row = [
            track or "",
            answers,
            passed,
            intake.visible_steps(track, answers),
            intake.missing(track, answers),
            intake.next_steps(track, answers, set(passed)),
            intake.ready(track, answers),
            t.priority or "",
            t.reasons,
            t.routing,
        ]
        out.append(json.dumps(row, separators=(",", ":")))
    return out


def places() -> list[str]:
    """What may be said for a place, a tab, and the units that fit it."""
    kinds = sorted({w for words in intake._KIND_WORDS.values() for w in words})
    said = ["", " ", "the", "it's", "Peenya's factory", "\u0130ndiranagar store", "Peenya\u00b2"]
    for u in intake.UNITS:
        code, name, city = u["code"], u["name"], str(u.get("city") or "")
        said += [
            code,
            code.lower().replace("-", " "),
            code.replace("-", ""),
            name,
            city,
            f"{code}x",
        ]
        said += [name.upper(), f"the {name} in {city}", f"{city} {u['kind']}", name.split()[0]]
        said += [f"our {k} in {city}" for k in kinds[::5]]
        said += [f"{name.split()[0]} or a factory in Bengaluru"]
    said += [f"{k} {city}" for k in kinds for city in ("", "Pune", *intake._CITY_ALIASES)]
    return [
        text + "\t" + "; ".join(map(intake.unit_line, intake.find_units(text)))
        for text in dict.fromkeys(said)
    ]


def tables() -> dict[str, Any]:
    refs = ["", "-", "SPK-24051", "spk 1234567", "a1-22-b", " x - 1 ", "--1234--", "CC-٣٤٥٦"]
    return {
        "reports": reports(1200),
        "places": places(),
        "spelled": [[ref, brain._spell_ref(ref)] for ref in refs],
        "digits": [[d, brain._spell_digits(d)] for d in ("", "1", "123", "1234", "481290", "٣٤٥٦")],
    }


#: What the model reads of an answer, cut at 80 characters: of one byte, of three and of four,
#: and of two characters that are seen as one.
LETTERS = ("a", "\u0915", "\U0001f600", "\u0922\u093c", "\xe9", "e\u0301")


def told_evidence(triage: str) -> bool:
    """Whether the review takes a reason of the model's for one about evidence, and so adds
    none of its own."""
    b = brain.EthicsBrain(client=None)  # type: ignore[arg-type]
    b.track, b.answers, b.evidence_described = "ethics", dict(BRIBERY), "Two photos"
    b._send = lambda _move, _args: ""  # type: ignore[method-assign]
    turn = b.review(brain.ReviewRequest(**REVIEW | {"triage": [triage]}))
    try:
        turn.send(None)
    except StopIteration:
        return b.review_sent is not None and b.review_sent["triage"] == [triage]
    raise AssertionError("review waited")


def edges() -> dict[str, list[Any]]:
    rng = random.Random(7)
    short: list[Any] = [letter * n for letter in LETTERS for n in (26, 27, 39, 40, 41, 79, 80, 81)]
    short += ["a" * 76 + letter * 5 for letter in LETTERS]
    short += [[letter * 81, "b"] for letter in LETTERS] + [{"note": "\u0915" * 81, "none": ""}]
    short += [None, 0, -1, 2.0, 1.5, True, False, "", [], {}, [None, ""], "it's\n"]
    reasons = texts(rng, ["Has evidence", "EVIDENCE", "ev\u0130dence", "EV\u0130DENCE"], 300)
    return {
        "short": [[value, brain._short(value)] for value in short],
        "evidence": [[text, told_evidence(text)] for text in reasons],
    }
