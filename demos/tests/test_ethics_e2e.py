"""Sutrava Speak-Up, end to end: the real brain on a real socket, only the model scripted.

One agent answers the ethics helpline. A customer-service call is closed kindly
with the written "Okay, I've noted this" line and filed for customer care; an HR
request is noted for HR; a genuine concern opens the case workspace and is taken
step by step from ``data/intake.json`` (the [Report] note tells the model what is
filled and what to ask next), reviewed, and submitted by the caller, after which
the brain reads the reference and PIN slowly; someone in danger hears the
call-112 line first and the case is critical. Amounts said in words reach the
form in rupees, the caller's identity is never asked (anonymous, or typed on the
card), Hindi moves both legs, and a redial mid-intake keeps the report. The rules
(visible steps, ready, priority, routing) are unit-tested here and written to
``data/rules_cases.json`` for the page's vitest.

Run: ``cd demos && uv run pytest tests/test_ethics_e2e.py``
"""

from __future__ import annotations

import asyncio
import json
import re
from collections.abc import Iterator
from typing import Any

import pytest
from voqalize_demos.discovery import discover
from voqalize_demos.testing import Reply, ScriptedOpenAI, reply

from voqalize.conformance import VoqalizeDriver
from voqalize.sdk.wire import ConfigureFrame

from ._harness import DemoRig, check_greeting, check_turn, check_voice_pair, demo

discover()

from voqalize_demos._loaded.ethics import intake as g  # noqa: E402
from voqalize_demos._loaded.ethics import lines  # noqa: E402
from voqalize_demos._loaded.ethics.brain import (  # noqa: E402
    REJOIN,
    EthicsBrain,
    _spell_digits,  # pyright: ignore[reportPrivateUsage]
    _spell_ref,  # pyright: ignore[reportPrivateUsage]
)
from voqalize_demos._loaded.ethics.persona import PERSONA  # noqa: E402
from voqalize_demos._loaded.ethics.spoken import (  # noqa: E402
    amounts_note,
    inr,
    inr_short,
    parse_amounts,
    reconcile,
    speak_text,
)


@pytest.fixture(autouse=True)
def _no_call_carried() -> Iterator[None]:
    """Every test opens the same session id, so the redial store is cleared."""
    REJOIN.clear()
    yield
    REJOIN.clear()


def act(text: str, *calls: tuple[str, dict[str, Any]]) -> Reply:
    """A model reply that speaks and makes several calls, as one response does."""
    return Reply(text=text, calls=tuple(calls))


def _moves(rig: DemoRig | VoqalizeDriver, move: str | None = None) -> list[dict[str, Any]]:
    driver = rig if isinstance(rig, VoqalizeDriver) else rig.driver
    out = [
        dict(c.get("payload") or {}) for c in driver.ui_commands if c.get("command") == "stage_move"
    ]
    return [m for m in out if move is None or m["move"] == move]


def _args(rig: DemoRig | VoqalizeDriver, move: str) -> list[dict[str, Any]]:
    return [m["args"] for m in _moves(rig, move)]


async def _event(
    rig: DemoRig | VoqalizeDriver, name: str, data: dict[str, Any], by: str = "visitor"
) -> None:
    driver = rig if isinstance(rig, VoqalizeDriver) else rig.driver
    await driver.send_ui_event("stage_event", {"name": name, "by": by, "data": data})
    await asyncio.sleep(0.1)


def _brain(rig: DemoRig) -> EthicsBrain:
    brain = rig.brain
    assert isinstance(brain, EthicsBrain)
    return brain


def _inputs(llm: ScriptedOpenAI, i: int = -1) -> str:
    return json.dumps(llm.captured_inputs[i], ensure_ascii=False)


_INIT = {"surface": "ethics-web", "page": "/speak-up", "lang": "en"}
#: Asking who they are: never, on this line.
_IDENTITY = re.compile(
    r"(?:what(?:'s| is)|tell me|may I have|can I have|could you (?:give|tell) me) your "
    r"(?:full )?(?:name|phone|number|email)|who are you",
    re.I,
)


# ─── Opening and languages ────────────────────────────────────────────────────


async def test_the_greeting_is_confidential_and_never_asks_who_they_are() -> None:
    async with demo("ethics", ScriptedOpenAI()) as rig:
        greeting = await rig.driver.start_session(init=_INIT)
        check_greeting(rig, greeting)
        check_voice_pair(rig, voice=PERSONA.voices["en"], language="en")
        assert greeting is not None
        assert greeting.text.startswith(f"Hi, I'm {PERSONA.name}, on Sutrava's Speak-Up line.")
        assert "confidential" in greeting.text and "anonymous" in greeting.text
        assert "in your own words" in greeting.text
        assert not _IDENTITY.search(greeting.text)
        assert _brain(rig).track is None


async def test_a_hindi_session_configures_both_legs_and_greets_in_hindi() -> None:
    async with demo("ethics", ScriptedOpenAI()) as rig:
        greeting = await rig.driver.start_session(init={**_INIT, "lang": "hi"})
        check_greeting(rig, greeting)
        check_voice_pair(rig, voice=PERSONA.voices["hi"], language="hi")
        assert PERSONA.voices["hi"] == "omnivoice/priya"
        assert greeting is not None and "नमस्ते" in greeting.text
        assert PERSONA.name in greeting.text and "confidential" in greeting.text
        assert _brain(rig).lang == "hi"


async def test_the_toggle_mid_call_moves_both_legs_and_the_next_line_is_hindi() -> None:
    async with demo("ethics", ScriptedOpenAI()) as rig:
        await rig.driver.start_session(init=_INIT)
        await rig.driver.send_ui_event("language_requested", {"language": "hi", "by": "visitor"})
        await asyncio.sleep(0.1)
        check_voice_pair(rig, voice=PERSONA.voices["hi"], language="hi")
        assert rig.command("language_changed") == {"language": "hi"}
        said = await rig.driver.user_idle()
        assert said.text.startswith("ज़रूर")


async def test_a_workspace_already_open_resumes_without_a_fresh_hello() -> None:
    init = {
        **_INIT,
        "intake": {
            "track": "ethics",
            "step": "relationship",
            "answers": {"description": "x", "category": "fraud"},
        },
    }
    async with demo("ethics", ScriptedOpenAI()) as rig:
        greeting = await rig.driver.start_session(init=init)
        assert greeting is not None and "already open" in greeting.text
        b = _brain(rig)
        assert b.track == "ethics" and b.answers["category"] == "fraud"
        assert b.next_up()[0] == "relationship"


# ─── Service and HR: closed kindly, filed for the team ────────────────────────


async def test_a_service_complaint_is_closed_politely_and_noted() -> None:
    late = "My order hasn't arrived, it's been ten days."
    llm = ScriptedOpenAI(
        {
            late: act(
                "I'm sorry about the wait. If you have the order number handy, you can type it "
                "on the screen.",
                ("begin", {"track": "service"}),
                ("choose", {"field": "service_kind", "options": ["delayed"]}),
            ),
            "It's SUT-482913.": act(
                "Thank you.",
                ("write", {"field": "order_ref", "text": "SUT-482913"}),
                (
                    "close_noted",
                    {
                        "summary": "Order SUT-482913 has not arrived after ten days.",
                        "order_ref": "SUT-482913",
                    },
                ),
            ),
        }
    )
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        first = await rig.driver.user_says(late)
        check_turn(rig, first)
        assert _args(rig, "intake.begin") == [{"track": "service"}]
        assert _args(rig, "intake.choose") == [{"field": "service_kind", "options": ["delayed"]}]
        assert "[Report: not opened yet" in _inputs(llm)

        close = await rig.driver.user_says("It's SUT-482913.")
        check_turn(rig, close)
        (noted,) = _args(rig, "intake.noted")
        assert noted["order_ref"] == "SUT-482913" and "ten days" in noted["summary"]
        assert "Okay, I've noted this. I'll pass it to the team" in close.text
        assert "customer care will reach out" in close.text
        assert len(llm.requests) == 2, "the close is the brain's line: one request a turn"
        for turn in (first, close):
            assert not _IDENTITY.search(turn.text)
            assert "wrong line" not in turn.text and "discard" not in turn.text
        assert not _moves(rig, "intake.review")

        await _event(rig, "case.noted", {"ref": "CC-61042", "kind": "service", "label": "filed"})
        b = _brain(rig)
        assert b.filed == {"ref": "CC-61042", "kind": "service"}
        assert b.priority() is None and b.routing() == []


async def test_an_hr_grievance_is_noted_for_hr() -> None:
    ask = "My leave encashment hasn't been paid. I work at the Indiranagar store."
    llm = ScriptedOpenAI(
        {
            ask: act(
                "I'll note this for HR.",
                ("begin", {"track": "hr"}),
                ("choose", {"field": "hr_kind", "options": ["leave"]}),
                ("set_place", {"place": "Indiranagar store", "field": "hr_unit"}),
                ("close_noted", {"summary": "Leave encashment not paid; works at a store."}),
            )
        }
    )
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        turn = await rig.driver.user_says(ask)
        check_turn(rig, turn)
        assert _args(rig, "intake.begin") == [{"track": "hr"}]
        (where,) = _args(rig, "intake.where")
        assert where["unit_code"] == "ST-BLR-07" and where["field"] == "hr_unit"
        assert "I'll pass it to the HR team" in turn.text
        assert _args(rig, "intake.noted")
        assert _brain(rig).answers["hr_unit"]["unit_code"] == "ST-BLR-07"


# ─── POSH, anonymous, end to end ──────────────────────────────────────────────

_POSH = "My manager keeps sending me messages at night and comments on how I look."


def _posh_llm() -> ScriptedOpenAI:
    return ScriptedOpenAI(
        {
            _POSH: act(
                "I'm sorry this is happening to you. I've opened a confidential report, and you "
                "can pause or skip any question. How are you connected to Sutrava?",
                ("begin", {"track": "ethics"}),
                ("set_category", {"category": "posh", "issue_types": ["sexual_harassment"]}),
                ("write", {"field": "description", "text": _POSH}),
                ("choose", {"field": "posh_role", "options": ["affected"]}),
                ("choose", {"field": "posh_relation", "options": ["manager"]}),
                ("choose", {"field": "posh_nature", "options": ["verbal", "online"]}),
                ("add_person", {"kind": "subject", "role": "Manager"}),
            ),
            "I work at the corporate office, in design.": act(
                "Thank you. You can share your name, keep it confidential, or stay fully "
                "anonymous. Which would you prefer?",
                ("choose", {"field": "relationship", "options": ["employee_corporate"]}),
            ),
            "I'd rather stay anonymous.": act(
                "Of course, you're anonymous. Did it happen once, or more than once?",
                ("set_anonymity", {"mode": "anonymous"}),
            ),
            "Every week since September, it's still going on.": act(
                "I've noted that. Are you safe right now?",
                ("choose", {"field": "posh_frequency", "options": ["ongoing"]}),
                ("set_when", {"kind": "ongoing", "start": "2026-09"}),
            ),
            "Yes, I'm safe. I'd just like not to report to him.": act(
                "Noted. Where did this happen?",
                ("choose", {"field": "safe_now", "options": ["yes"]}),
                ("choose", {"field": "interim_relief", "options": ["separate"]}),
            ),
            "At the corporate office.": act(
                "Have you told anyone about this before?",
                ("set_place", {"place": "corporate office"}),
            ),
            "No, nobody.": act(
                "Do you have anything that shows this, like screenshots?",
                ("choose", {"field": "reported_before", "options": ["no"]}),
                ("go_to_step", {"step": "evidence"}),
            ),
            "That's everything, please write it up.": act(
                "Let me put it together.",
                ("skip", {"step": "retaliation_fear"}),
                ("skip", {"step": "outcome"}),
                (
                    "review",
                    {
                        "title": "Sexual harassment by a manager at the corporate office",
                        "summary": "An employee at the corporate office reports that their "
                        "manager sends messages at night and comments on their appearance. It "
                        "has happened weekly since September 2026 and is ongoing.",
                        "timeline": ["Sep 2026 | Messages and comments begin, weekly"],
                        "statements": [_POSH],
                        "triage": ["Specific, repeated conduct; screenshots uploaded."],
                        "next_steps": ["Refer to the Internal Committee."],
                        "questions": ["What do the messages say, and when were they sent?"],
                        "short_version": "Your manager has been sending you messages at night "
                        "and commenting on how you look, every week since September.",
                    },
                ),
            ),
        }
    )


async def test_a_posh_report_end_to_end_stays_anonymous_and_reads_the_ref_and_pin() -> None:
    llm = _posh_llm()
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        first = await rig.driver.user_says(_POSH)
        check_turn(rig, first)
        assert _args(rig, "intake.begin") == [{"track": "ethics"}]
        assert _args(rig, "intake.category") == [
            {"category": "posh", "issue_types": ["sexual_harassment"]}
        ]
        assert {"field": "posh_nature", "options": ["verbal", "online"]} in _args(
            rig, "intake.choose"
        )
        assert _args(rig, "intake.person") == [{"kind": "subject", "role": "Manager"}]
        b = _brain(rig)
        assert b.next_up()[0] == "relationship"

        await rig.driver.user_says("I work at the corporate office, in design.")
        await rig.driver.user_says("I'd rather stay anonymous.")
        assert _args(rig, "intake.anonymity") == [{"mode": "anonymous"}]
        await rig.driver.user_says("Every week since September, it's still going on.")
        seen = _inputs(llm)
        assert "never ask for or repeat their name or contact" in seen
        assert "next to ask, in order: posh_frequency" in seen
        await rig.driver.user_says("Yes, I'm safe. I'd just like not to report to him.")
        await rig.driver.user_says("At the corporate office.")
        assert _args(rig, "intake.where")[-1]["unit_code"] == "CORP-BLR"
        await rig.driver.user_says("No, nobody.")
        assert {"step": "evidence"} in _args(rig, "intake.step")
        await _event(
            rig,
            "evidence.changed",
            {"count": 2, "names": ["chat-1.png", "chat-2.png"], "label": "2 files"},
        )
        assert b.evidence == ["chat-1.png", "chat-2.png"]
        assert g.ready("ethics", b.answers)
        assert "how_known" not in g.visible_steps("ethics", b.answers), "she is the affected one"

        turn = await rig.driver.user_says("That's everything, please write it up.")
        check_turn(rig, turn)
        (review,) = _args(rig, "intake.review")
        assert review["title"].startswith("Sexual harassment")
        assert "short_version" not in review
        assert "I've written up your report" in turn.text
        assert "every week since September" in turn.text and "press Submit" in turn.text
        assert "submitted" not in turn.text.lower()
        assert b.priority() == "high" and b.routing() == ["ic"]
        assert not any("name" in a for a in _args(rig, "intake.anonymity"))

        await _event(
            rig,
            "case.submitted",
            {"ref": "SPK-24051", "pin": "481290", "kind": "ethics", "label": "SPK-24051"},
        )
        said = await rig.driver.user_idle()
        assert "Your reference is S P K, 2 4 0, 5 1." in said.text
        assert "Your PIN is 4 8 1, 2 9 0." in said.text
        assert "Internal Committee" in said.text and "(POSH)" not in said.text
        assert "Since you're anonymous" in said.text
        assert b.filed is not None and b.filed["ref"] == "SPK-24051"
        for t in llm.requests:
            for item in t.get("input") or []:
                if isinstance(item, dict) and item.get("role") == "assistant":
                    assert not _IDENTITY.search(str(item.get("content")))


# ─── Bribery with evidence and a spoken amount ────────────────────────────────

_BRIBE = (
    "The purchase manager at the Peenya factory takes cash from a fabric vendor, about dedh "
    "lakh every month. I've seen it."
)


async def test_a_bribery_report_with_evidence_gets_its_amount_priority_and_routing() -> None:
    llm = ScriptedOpenAI(
        {
            _BRIBE: act(
                "Thank you for telling me. I've opened a report and noted the cash and the "
                "Peenya factory. How are you connected to Sutrava?",
                ("begin", {"track": "ethics"}),
                ("set_category", {"category": "bribery", "issue_types": ["kickbacks"]}),
                ("write", {"field": "description", "text": _BRIBE}),
                ("choose", {"field": "brib_direction", "options": ["employee_received"]}),
                ("choose", {"field": "brib_form", "options": ["cash"]}),
                # The model misreads "dedh lakh" as 1.5: the brain records what was said.
                ("set_number", {"field": "brib_amount", "value": 1}),
                ("choose", {"field": "brib_frequency", "options": ["regular"]}),
                ("set_place", {"place": "the Peenya factory"}),
                ("add_person", {"kind": "subject", "role": "Purchase manager"}),
                ("choose", {"field": "how_known", "options": ["saw"]}),
            ),
            "Can you just write it up now?": act("Let me check.", ("review", _REVIEW)),
            "An inspector from the labour office gets a share too.": act(
                "That matters; I've noted a government official is involved. When did this start?",
                ("choose", {"field": "brib_official", "options": ["yes"]}),
            ),
            "Since June. I haven't told anyone.": act(
                "Noted. Do you have any documents?",
                ("set_when", {"kind": "ongoing", "start": "2026-06"}),
                ("choose", {"field": "reported_before", "options": ["no"]}),
                ("go_to_step", {"step": "evidence"}),
            ),
            "I've uploaded it. That's all.": act(
                "Putting it together.",
                ("skip", {"step": "retaliation_fear"}),
                ("skip", {"step": "outcome"}),
                ("review", _REVIEW),
            ),
        }
    )
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        await rig.driver.user_says(_BRIBE)
        assert "'dedh lakh' = about 150000 rupees" in _inputs(llm)
        (amount,) = _args(rig, "intake.number")
        assert amount == {"field": "brib_amount", "value": 150000, "approx": True}
        assert _args(rig, "intake.where") == [
            {"field": "where", "unit_code": "FAC-PNY", "city": "Bengaluru"}
        ]
        b = _brain(rig)
        assert b.answers["brib_amount"] == 150000
        assert b.priority() == "medium"

        early = await rig.driver.user_says("Can you just write it up now?")
        assert "Before I write it up, one more thing." in early.text
        assert "How are you connected to Sutrava?" in early.text
        assert not _moves(rig, "intake.review")

        # The caller clicks and types on the page themselves.
        await _event(
            rig,
            "intake.changed",
            {"field": "relationship", "value": "employee_factory", "label": "Employee, factory"},
        )
        await _event(
            rig,
            "intake.changed",
            {"field": "anonymity", "value": "confidential", "label": "Confidential"},
        )
        await _event(rig, "contact.changed", {"label": "gave a name and contact"})
        assert b.answers["relationship"] == "employee_factory" and b.contact_given

        await rig.driver.user_says("An inspector from the labour office gets a share too.")
        seen = _inputs(llm)
        assert "set relationship" in seen, "the caller's own click reached the model"
        assert "they have typed their contact" in seen
        await rig.driver.user_says("Since June. I haven't told anyone.")
        await _event(
            rig,
            "evidence.changed",
            {"count": 1, "names": ["po-4471.jpg"], "label": "1 file"},
        )
        assert b.answers["evidence"] == ["po-4471.jpg"]

        done = await rig.driver.user_says("I've uploaded it. That's all.")
        check_turn(rig, done)
        assert _args(rig, "intake.review"), "ready now: the review is on screen"
        assert "press Submit" in done.text
        assert b.priority() == "high"
        assert g.priority("ethics", b.answers)[1] == ["A government official is involved"]
        assert b.routing() == ["internal_audit", "audit_committee", "legal"]

        await _event(
            rig,
            "case.submitted",
            {"ref": "SPK-24052", "pin": "905512", "kind": "ethics", "label": "SPK-24052"},
        )
        said = await rig.driver.user_idle()
        assert "Internal Audit, Audit Committee Chair and Legal" in said.text
        assert "Since you're anonymous" not in said.text


_REVIEW: dict[str, Any] = {
    "title": "Cash kickbacks from a fabric vendor at the Peenya factory",
    "summary": "A factory employee reports that the purchase manager receives cash from a "
    "fabric vendor, about ₹1.5 lakh a month, since June 2026. A labour office inspector "
    "is said to receive a share.",
    "timeline": ["Jun 2026 | Monthly cash payments begin"],
    "triage": ["Seen first-hand; a purchase order scan uploaded."],
    "next_steps": ["Review purchase orders with the vendor since June."],
    "questions": ["Which vendor, and which purchase orders?"],
    "short_version": "The purchase manager at Peenya takes about ₹1.5 lakh in cash every month "
    "from a fabric vendor, and an inspector gets a share.",
}


# ─── Danger ───────────────────────────────────────────────────────────────────


async def test_imminent_danger_hears_112_first_and_is_critical() -> None:
    fire = "There's a fire at the Tiruppur factory right now, people are stuck upstairs!"
    llm = ScriptedOpenAI(
        {
            fire: act(
                "",
                ("begin", {"track": "danger"}),
                ("set_category", {"category": "safety", "issue_types": ["workplace_safety"]}),
                ("write", {"field": "description", "text": fire}),
                ("choose", {"field": "safety_now", "options": ["yes"]}),
                ("choose", {"field": "safety_hazard", "options": ["fire"]}),
                ("set_place", {"place": "Tiruppur factory"}),
            )
        }
    )
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        turn = await rig.driver.user_says(fire)
        check_turn(rig, turn)
        assert turn.text.startswith("First, if anyone is in danger right now, please call 112")
        assert _args(rig, "intake.begin") == [{"track": "danger"}]
        assert _args(rig, "intake.where")[0]["unit_code"] == "FAC-TUP"
        b = _brain(rig)
        assert b.track == "danger" and b.priority() == "critical"
        assert b.routing() == ["ehs"]


# ─── A customer complaint that is an ethics case ──────────────────────────────


async def test_a_customer_complaint_alleging_a_bribe_becomes_an_ethics_case() -> None:
    first = "I went to exchange a shirt at the Indiranagar store."
    then = "The staff member said he'd only do it if I paid him 500 rupees in cash on the side."
    llm = ScriptedOpenAI(
        {
            first: act(
                "I'm sorry the exchange was a problem. What happened at the store?",
                ("begin", {"track": "service"}),
                ("choose", {"field": "service_kind", "options": ["exchange"]}),
                ("set_place", {"place": "Indiranagar store", "field": "store"}),
            ),
            then: act(
                "Thank you for telling me; that is something our ethics office looks into. "
                "I've noted the store and the amount. Would you like to share your name, keep "
                "it confidential, or stay anonymous?",
                ("begin", {"track": "ethics"}),
                ("set_category", {"category": "bribery", "issue_types": ["bribery"]}),
                ("write", {"field": "description", "text": f"{first} {then}"}),
                ("choose", {"field": "relationship", "options": ["customer"]}),
                ("choose", {"field": "brib_direction", "options": ["offered"]}),
                ("set_number", {"field": "brib_amount", "value": 500, "approx": False}),
                ("set_place", {"place": "Indiranagar store"}),
                ("add_person", {"kind": "subject", "role": "Store staff member"}),
            ),
        }
    )
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        await rig.driver.user_says(first)
        turn = await rig.driver.user_says(then)
        check_turn(rig, turn)
        assert _args(rig, "intake.begin") == [{"track": "service"}, {"track": "ethics"}]
        assert _args(rig, "intake.category") == [
            {"category": "bribery", "issue_types": ["bribery"]}
        ]
        assert not _moves(rig, "intake.noted"), "never closed as a service matter"
        b = _brain(rig)
        assert b.track == "ethics" and b.answers["category"] == "bribery"
        assert b.answers["where"]["unit_code"] == "ST-BLR-07"
        assert b.answers["brib_amount"] == 500
        assert b.priority() == "medium"
        assert b.next_up()[0] == "anonymity"


# ─── Redial mid-intake ────────────────────────────────────────────────────────


def _redials(driver: VoqalizeDriver) -> list[bool | None]:
    return [
        r.config.redial.enabled
        for r in driver.requests
        if isinstance(r, ConfigureFrame) and r.config.redial is not None
    ]


async def test_a_redial_mid_intake_keeps_the_report() -> None:
    from voqalize_demos.discovery import build_for

    from voqalize.conformance import (
        BrainServer,
        DirectConnection,
        generate_keypair,
        mint_voqalize_token,
    )

    llm = _posh_llm()
    llm_after = "What did I tell you first?"
    build = build_for("ethics")
    built: list[EthicsBrain] = []

    def _build() -> Any:
        brain = build(llm)  # type: ignore[arg-type]
        built.append(brain)  # type: ignore[arg-type]
        return brain

    keypair = generate_keypair()
    server = BrainServer(_build, host="127.0.0.1", port=0, public_keys=keypair.public_pem)
    port = await server.start()
    sid = "ethics-redial-e2e"

    def driver() -> VoqalizeDriver:
        token = mint_voqalize_token(
            private_key_pem=keypair.private_pem, session_id=sid, agent_id="ethics"
        )
        return VoqalizeDriver(
            DirectConnection(f"ws://127.0.0.1:{port}", sid, token=token),
            session_id=sid,
            default_timeout=10.0,
        )

    first, second = driver(), driver()
    try:
        await first.open()
        greeting = await first.start_session(init=_INIT)
        assert greeting is not None and PERSONA.name in greeting.text
        assert _redials(first) == [True]
        await first.user_says(_POSH)
        await first.send_ui_event("language_requested", {"language": "hi", "by": "visitor"})
        await asyncio.sleep(0.1)
        await first.user_says("I'd rather stay anonymous.")
        before = built[-1]
        assert before.track == "ethics" and before.answers["anonymity"] == "anonymous"

        await first.aclose()
        for _ in range(50):
            if len(REJOIN):
                break
            await asyncio.sleep(0.02)
        await asyncio.sleep(0.1)
        assert len(REJOIN) == 1, "the dropped call is held for a redial"

        await second.open()
        again = await second.start_session(init=_INIT, greeting_timeout=0.5)
        assert again is None, "no second greeting on a rejoined call"
        after = built[-1]
        assert after is not before
        assert after.track == "ethics" and after.answers["category"] == "posh"
        assert after.answers["posh_nature"] == ["verbal", "online"]
        assert after.answers["anonymity"] == "anonymous" and after.lang == "hi"
        check_voice_pair(
            DemoRig(name="ethics", server=server, driver=second, _built=[]),
            voice=PERSONA.voices["hi"],
            language="hi",
        )
        await second.user_says(llm_after)
        last = json.dumps(llm.captured_inputs[-1], ensure_ascii=False)
        assert _POSH in last, "the history came across"
        assert "never ask for or repeat their name" in last
    finally:
        await second.aclose()
        await server.aclose()


# ─── The rules (intake.py), the page's twin ───────────────────────────────────


def test_the_rules_cases_are_current() -> None:
    """data/rules_cases.json is what the page's vitest holds rules.ts to."""
    path = g.ROOT / "data" / "rules_cases.json"
    before = path.read_text(encoding="utf-8") if path.exists() else ""
    g.write_cases()
    assert path.read_text(encoding="utf-8") == before, "rules_cases.json was stale; rewritten"
    cases = json.loads(before)["cases"]
    assert len(cases) >= 25
    assert {c["track"] for c in cases} == {"ethics", "danger", "service", "hr"}


def test_visible_steps_follow_when_and_unless() -> None:
    base = {"category": "labour", "labour_kind": ["wages"]}
    assert "labour_ages" not in g.visible_steps("ethics", base)
    assert "labour_ages" in g.visible_steps("ethics", {**base, "labour_kind": ["child"]})
    assert "how_known" not in g.visible_steps(
        "ethics", {"category": "posh", "posh_role": "affected"}
    )
    assert "how_known" in g.visible_steps("ethics", {"category": "posh", "posh_role": "witness"})
    assert "retaliation_fear" not in g.visible_steps("ethics", {"category": "retaliation"})
    assert "data_count" not in g.visible_steps(
        "ethics", {"category": "data", "data_whose": "company"}
    )
    assert "store" not in g.visible_steps("service", {"service_kind": "delayed"})
    assert "store" in g.visible_steps("service", {"service_kind": "store"})
    steps = g.visible_steps("ethics", {"category": "bribery"})
    assert steps[:4] == ["description", "category", "relationship", "anonymity"]
    assert steps[4:10] == g.CATEGORIES["bribery"]["questions"]
    assert steps[-1] == "review"


def test_ready_needs_every_visible_required_answer() -> None:
    answers: dict[str, Any] = {
        "description": "x",
        "category": "conduct",
        "relationship": "public",
        "anonymity": "anonymous",
        "conduct_kind": ["vandalism"],
        "when": {"kind": "unsure"},
        "where": {"city": "Pune"},
        "how_known": "saw",
        "reported_before": "no",
    }
    assert g.missing("ethics", answers) == ["people"]
    assert g.ready("ethics", {**answers, "people": [], "people_none": True})
    assert g.ready("ethics", {**answers, "people": [{"kind": "subject", "role": "Guard"}]})
    assert not g.ready("service", {"service_kind": "delayed"}), "service is never reviewed"


def test_priority_and_routing_follow_the_rules() -> None:
    assert g.priority("ethics", {"category": "bribery", "brib_official": "yes"}) == (
        "high",
        ["A government official is involved"],
    )
    assert g.priority("ethics", {"category": "fraud", "fraud_amount": 1000000})[0] == "high"
    assert g.priority("ethics", {"category": "fraud", "fraud_amount": 999999})[0] == "medium"
    assert g.priority("ethics", {"category": "conduct"}) == (
        "low",
        ["Code of conduct concerns are low by default"],
    )
    assert g.priority("danger", {})[0] == "critical"
    assert g.priority("ethics", {"category": "labour", "labour_kind": ["forced"]})[0] == "critical"
    assert g.priority("service", {"service_kind": "delayed"}) == (None, [])
    teams, note = g.routing("ethics", {"category": "data", "data_what": ["upsi"]})
    assert teams == ["grievance_officer", "legal", "compliance_officer"]
    assert note is not None and "DPDP" in note
    assert g.routing("ethics", {"category": "posh", "relationship": "customer"})[0] == [
        "ic",
        "hr_head",
    ]
    assert g.routing("danger", {"category": "safety"})[0] == ["ehs"], "de-duplicated"


def test_next_steps_skip_what_is_answered_or_passed() -> None:
    answers = {"description": "x", "category": "fraud", "relationship": "vendor"}
    assert g.next_steps("ethics", answers)[:2] == ["anonymity", "fraud_kind"]
    assert g.next_steps("ethics", answers, {"anonymity"})[0] == "fraud_kind"
    told = {**answers, "reported_before": "manager"}
    nxt = g.next_steps("ethics", told)
    assert nxt[nxt.index("evidence") - 1] == "reported_outcome", "asked inline, right after"


@pytest.mark.parametrize(
    ("said", "code"),
    [
        ("Peenya factory", "FAC-PNY"),
        ("the Indiranagar store", "ST-BLR-07"),
        ("st blr 07", "ST-BLR-07"),
        ("Tiruppur factory", "FAC-TUP"),
        ("the warehouse in Bhiwandi", "WH-BHW"),
        ("the website", "ECOM"),
        ("head office", "CORP-BLR"),
        ("our Bandra store in Bombay", "ST-MUM-03"),
    ],
)
def test_units_are_found_by_name_city_or_code(said: str, code: str) -> None:
    assert [u["code"] for u in g.find_units(said)] == [code]


def test_a_city_alone_is_not_one_unit() -> None:
    assert len(g.find_units("Bengaluru")) > 1
    assert g.find_units("Narnia") == []


# ─── Amounts both ways, and the written lines ─────────────────────────────────


@pytest.mark.parametrize(
    ("said", "rupees"),
    [
        ("about dedh lakh", 150000),
        ("1.5 lakh", 150000),
        ("one and a half lakh", 150000),
        ("15 hazaar", 15000),
        ("15k", 15000),
        ("2 crore", 20000000),
        ("डेढ़ लाख", 150000),
        ("sava do lakh", 225000),
    ],
)
def test_spoken_amounts_are_read_in_rupees(said: str, rupees: int) -> None:
    (heard,) = parse_amounts(said)
    assert heard.value == rupees
    note = amounts_note(said)
    assert note is not None and str(rupees) in note


def test_a_misread_amount_is_put_right_and_a_said_one_stands() -> None:
    assert reconcile(1.5, ["It was dedh lakh"])[0] == 150000
    assert reconcile(15, ["15k a month"])[0] == 15000
    assert reconcile(150000, ["It was dedh lakh"]) == (150000, None)
    assert reconcile(500, ["he asked for 500 rupees"]) == (500, None)
    assert reconcile(2000, ["nothing about money"]) == (2000, None)


def test_amounts_are_written_for_the_voice() -> None:
    assert inr(150000) == "₹1,50,000" and inr_short(150000) == "₹1.5 lakh"
    assert inr_short(20000000) == "₹2 crore" and inr_short(15000) == "₹15,000"
    assert speak_text("₹1.5 lakh", "en") == "₹1.5 lakh"
    assert speak_text("₹8 to 12 lakh", "en") == "eight to twelve lakh rupees"
    assert speak_text("₹1.5 लाख", "hi") == "₹1.5 लाख"


def test_the_reference_and_pin_are_read_slowly() -> None:
    assert _spell_ref("SPK-24051") == "S P K, 2 4 0, 5 1"
    assert _spell_ref("CC-61042") == "C C, 6 1 0, 4 2"
    assert _spell_digits("481290") == "4 8 1, 2 9 0"


#: A masculine first-person Hindi verb: the persona is a woman.
_MASCULINE = re.compile(r"(?:ता|रहा|चुका) (?:हूँ|हूं)|ूँगा|ूंगा|सकता हूँ")


def test_every_written_line_is_in_every_language_and_feminine_in_hindi() -> None:
    assert PERSONA.hindi_forms == "feminine"
    for table in (lines.GREETING, lines.SAID, lines.NUDGE):
        for key, row in table.items():
            assert set(PERSONA.languages) <= set(row), key
            assert not _MASCULINE.search(row["hi"]), key
    for row in lines.LANDED.values():
        for line in row["hi"]:
            assert not _MASCULINE.search(line)
    for text in lines.ASK_HI.values():
        assert not _MASCULINE.search(text)
    service = lines.SAID["service_close"]["en"]
    assert service.startswith("Okay, I've noted this. I'll pass it to the team")
    assert "112" in lines.SAID["danger"]["en"] and "112" in lines.SAID["danger"]["hi"]


def test_every_question_in_the_graph_has_hindi() -> None:
    """A field the agent asks has its question in Hindi too (lines.ASK_HI)."""
    asked = {
        fid for fid, f in g.FIELDS.items() if f.get("ask") and not str(f["ask"]).startswith("(")
    }
    assert asked <= set(lines.ASK_HI), sorted(asked - set(lines.ASK_HI))


def test_the_prompt_is_driven_by_the_graph() -> None:
    from voqalize_demos._loaded.ethics.prompt import system_instruction

    text = system_instruction(PERSONA)
    assert PERSONA.name in text
    for c in g.CATEGORIES.values():
        assert c["agent"] in text
    for fid in ("brib_official", "posh_nature", "safety_injury", "how_known"):
        assert f"- {fid} (" in text
    assert "Never ask who they are" in text


async def test_an_idle_spell_after_review_nudges_once() -> None:
    reply_text = reply("Okay.")
    async with demo("ethics", ScriptedOpenAI(default=reply_text)) as rig:
        await rig.driver.start_session(init=_INIT)
        b = _brain(rig)
        b.track = "ethics"
        b.review_sent = {"title": "x"}
        said = await rig.driver.user_idle()
        assert "press Submit" in said.text


async def test_a_silent_fill_is_floored_with_the_next_question() -> None:
    """The model filled the screen and said nothing: the brain says a landed line
    and the next question from the graph, never silence."""
    said = "Someone in accounts is faking expense bills."
    llm = ScriptedOpenAI(
        {
            said: act(
                "",
                ("begin", {"track": "ethics"}),
                ("set_category", {"category": "fraud", "issue_types": ["false_expense_claims"]}),
                ("write", {"field": "description", "text": said}),
            )
        }
    )
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        turn = await rig.driver.user_says(said)
        check_turn(rig, turn)
        assert turn.text == "Noted. " + g.FIELDS["relationship"]["ask"]


async def test_no_one_else_and_described_evidence_reach_the_page() -> None:
    said = "A guard at the Bhiwandi warehouse comes to work drunk."
    llm = ScriptedOpenAI(
        {
            said: act(
                "I've noted that. Did anyone else see it?",
                ("begin", {"track": "ethics", "description": said, "category": "conduct"}),
            ),
            "No one else saw it. There's CCTV, but I can't get it.": act(
                "Noted.",
                ("no_one_else", {}),
                ("describe_evidence", {"text": "CCTV at the warehouse gate"}),
            ),
        }
    )
    async with demo("ethics", llm) as rig:
        await rig.driver.start_session(init=_INIT)
        await rig.driver.user_says(said)
        await rig.driver.user_says("No one else saw it. There's CCTV, but I can't get it.")
        assert {"field": "people", "options": ["none"]} in _args(rig, "intake.choose")
        assert {
            "field": "evidence_note",
            "text": "CCTV at the warehouse gate",
            "mode": "replace",
        } in _args(rig, "intake.text")
        b = _brain(rig)
        assert b.answers["people_none"] and g.answered("people", b.answers)
        await _event(rig, "intake.changed", {"field": "evidence_note", "value": "CCTV only"})
        assert b.evidence_described == "CCTV only"
