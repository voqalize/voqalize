"""An Audience with Doom, end to end over the wire: no network, no key.

The real ``DoomBrain`` on a real ``brain_server`` socket, driven by the conformance
``VoqalizeDriver``, with only the model scripted (``ScriptedGemini``) and the clock
faked, so six minutes pass in no time. The content is the small fixture under
``tests/fixtures/doom/``, in the same shape as the real files.

What this file holds:

* the act flow: Summons, Chronicle, Trial, Verdict, Unmasking, dismiss;
* the rival refused once, then granted;
* the Trial's scoring, a timeout (from the screen and from the clock), and the
  three-strikes end;
* the bargain, once;
* the time cap;
* and, in every test, that every action the brain dispatched validates against
  its class (:func:`_check_actions`).

Run: ``cd demos && uv run pytest tests/test_doom_*.py -q``
"""

from __future__ import annotations

import asyncio
import random
from pathlib import Path
from typing import Any

from voqalize_demos.discovery import discover
from voqalize_demos.testing import ScriptedGemini, call, reply, reply_and_call

from voqalize.sdk.stage import StageCue, StageMove

from ._harness import DemoRig, check_greeting, check_turn, check_voice_pair, demo_from

discover()

from voqalize_demos._loaded.doom.brain import (  # noqa: E402
    CAP_S,
    CHRONICLE_END_S,
    QUESTION_SECONDS,
    AskQuestion,
    BargainAnswered,
    CloseBargain,
    CrowdAnnounce,
    Crown,
    Dismiss,
    DoomBrain,
    EnterScene,
    HostReset,
    JudgeAnswer,
    MicMuted,
    OfferBargain,
    QuestionTimedOut,
    SetAddress,
    Suggest,
    Unmask,
)
from voqalize_demos._loaded.doom.content import load_content  # noqa: E402
from voqalize_demos._loaded.doom.prompts import GREETING  # noqa: E402
from voqalize_demos._loaded.doom.trial import Trial, Verdict  # noqa: E402

FIXTURE = load_content(Path(__file__).parent / "fixtures" / "doom")
SEED = 7

#: Every action the brain may send, by wire name.
ACTIONS: dict[str, type[Any]] = {
    cls.__voqal_action__: cls
    for cls in (
        EnterScene,
        SetAddress,
        AskQuestion,
        JudgeAnswer,
        OfferBargain,
        CloseBargain,
        Crown,
        CrowdAnnounce,
        Unmask,
        Dismiss,
        Suggest,
        StageCue,
        StageMove,
    )
}

#: The pinned wire names: these must match window.doom.dispatch on the page.
PINNED = {
    "enter_scene",
    "set_address",
    "ask_question",
    "judge_answer",
    "offer_bargain",
    "close_bargain",
    "crown",
    "crowd_announce",
    "unmask",
    "dismiss",
    "suggest",
    "stage_cue",
    "stage_move",
}

#: The Stage moves the page plays (frontend/src/stage/scene.json).
MOVES = {"doom.chapter", "doom.focus", "doom.map", "doom.camera", "doom.mood", "doom.refuse"}


class Clock:
    """A clock the test moves by hand."""

    def __init__(self) -> None:
        self.now = 1000.0

    def __call__(self) -> float:
        return self.now

    def at(self, elapsed: float) -> None:
        """Put the clock ``elapsed`` seconds after the session started (1000.0)."""
        self.now = 1000.0 + elapsed


def _rig(llm: ScriptedGemini, clock: Clock):
    return demo_from(
        "doom",
        lambda: DoomBrain(
            client=llm,  # type: ignore[arg-type]
            content=FIXTURE,
            clock=clock,
            rng=random.Random(SEED),
        ),
    )


def _plan(verdicts: list[Verdict]) -> list[str]:
    """The question ids the brain will ask for these verdicts, from the same seed."""
    trial = Trial(bank=list(FIXTURE.trivia.questions), rng=random.Random(SEED))
    ids: list[str] = []
    for verdict in verdicts:
        question = trial.next_question()
        if question is None:
            break
        ids.append(question.id)
        trial.judge(verdict)
    return ids


def _commands(rig: DemoRig) -> list[tuple[str, dict[str, Any]]]:
    return [
        (str(c.get("command")), dict(c.get("payload") or {}))
        for c in rig.driver.ui_commands
        if not str(c.get("command", "")).startswith("__")
    ]


def _payloads(rig: DemoRig, name: str) -> list[dict[str, Any]]:
    return [p for n, p in _commands(rig) if n == name]


def _cues(rig: DemoRig) -> list[tuple[str, list[str]]]:
    """The cues the model wrote, as Stage sent them: (move, args)."""
    return [(p["move"], list(p["args"])) for p in _payloads(rig, "stage_cue")]


async def _apply(rig: DemoRig, outcome: str = "applied") -> None:
    """The page's answer to every Stage move it has not answered yet."""
    answered: set[str] = rig.__dict__.setdefault("_answered", set())
    for p in [*_payloads(rig, "stage_cue"), *_payloads(rig, "stage_move")]:
        if p["call_ref"] in answered:
            continue
        answered.add(p["call_ref"])
        await rig.driver.send_ui_event(
            "stage_result", {"call_ref": p["call_ref"], "move": p["move"], "outcome": outcome}
        )
    await _settle()


def _moves(rig: DemoRig) -> list[tuple[str, dict[str, Any]]]:
    """The Stage moves the brain made itself: (move, args)."""
    return [(p["move"], dict(p["args"])) for p in _payloads(rig, "stage_move")]


def _check_actions(rig: DemoRig) -> None:
    """Every dispatched action is a known one and its payload validates against
    its class, with every declared field present (null included)."""
    for name, payload in _commands(rig):
        assert name in ACTIONS, f"unknown action {name!r}"
        cls = ACTIONS[name]
        cls.model_validate(payload)
        assert set(payload) == set(cls.model_fields), f"{name}: fields {sorted(payload)}"
        if name in ("stage_cue", "stage_move"):
            assert payload["move"] in MOVES, f"{name} for a move the page lacks: {payload}"


def _results(llm: ScriptedGemini) -> list[tuple[str, str]]:
    contents = llm.captured_contents[-1] if llm.captured_contents else []
    return [
        (
            str(part.function_response.name),
            str((part.function_response.response or {}).get("result", "")),
        )
        for content in contents
        for part in content.parts or []
        if part.function_response is not None
    ]


def _context(llm: ScriptedGemini) -> str:
    contents = llm.captured_contents[-1] if llm.captured_contents else []
    return " ".join(
        part.text or "" for content in contents for part in content.parts or [] if part.text
    )


async def _settle() -> None:
    await asyncio.sleep(0.1)


def test_wire_names_are_pinned() -> None:
    assert set(ACTIONS) == PINNED


# ─── The liveness floor ───────────────────────────────────────────────────────


async def test_doom_greets_in_emilys_voice_and_opens_on_the_throne() -> None:
    llm = ScriptedGemini()
    clock = Clock()
    async with _rig(llm, clock) as rig:
        greeting = await rig.driver.start_session()
        check_greeting(rig, greeting)
        assert greeting is not None
        assert greeting.text == GREETING
        check_voice_pair(rig, voice="aurivox-1/emily", language="en")
        assert llm.calls == [], "greet() called the model"
        scenes = [p["scene"] for p in _payloads(rig, "enter_scene")]
        assert scenes == ["summons", "throne"]
        _check_actions(rig)


# ─── The act flow ─────────────────────────────────────────────────────────────


async def test_the_whole_audience_from_summons_to_dismiss() -> None:
    ids = _plan(["right"] * 5)
    q = {i: next(x for x in FIXTURE.trivia.questions if x.id == i) for i in ids}
    script: dict[str, Any] = {
        "Call me Ananya.": call(
            "set_address",
            args={
                "args": {
                    "address_as": "Ananya",
                    "say": "Ananya. Doom will remember it. Choose a chapter of his Chronicle.",
                }
            },
        ),
        # The Chronicle needs no tool: Doom answers, and his cues move the hall.
        "Tell me about your origin.": reply(
            "{chapter: origin} Doom recites the fixture fact about origin. "
            "Ask of the village, or of the mountains."
        ),
        "What about the mountains?": reply(
            "{focus: Mountains} In the mountains the cold took Doom's father. Ask more."
        ),
        "Show me your country.": reply(
            "{map: latveria} Latveria. Every stone of it answers to Doom."
        ),
        "Enough, test me.": call(
            "begin_trial",
            args={"args": {"say": "Enough history. Now Doom asks, and you will answer."}},
        ),
    }
    for qid in ids:
        script[f"My answer is {q[qid].answer}"] = call(
            "judge_answer",
            args={
                "args": {
                    "question_id": qid,
                    "verdict": "right",
                    "say": "Correct. Doom concedes it, grudgingly.",
                }
            },
        )
    script["Yes, unmask."] = call(
        "unmask", args={"args": {"say": "Very well. See how this audience was made."}}
    )
    script["Goodbye, Doom."] = call(
        "dismiss", args={"args": {"say": "Go now, Ananya, and remember."}}
    )
    llm = ScriptedGemini(script)
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()

        turn = await rig.driver.user_says("Call me Ananya.")
        check_turn(rig, turn)
        assert turn.text == "Ananya. Doom will remember it. Choose a chapter of his Chronicle."
        assert rig.command("set_address") == {"address_as": "Ananya"}
        assert [p["scene"] for p in _payloads(rig, "enter_scene")][-1] == "chronicle"

        clock.at(20)
        turn = await rig.driver.user_says("Tell me about your origin.")
        assert turn.text.strip().startswith("Doom recites the fixture fact about origin.")
        assert "{" not in turn.text, "a cue was spoken"
        assert ("doom.chapter", ["origin"]) in _cues(rig)
        await rig.driver.user_says("What about the mountains?")
        assert ("doom.focus", ["Mountains"]) in _cues(rig)
        await rig.driver.user_says("Show me your country.")
        assert ("doom.map", ["latveria"]) in _cues(rig)
        await _apply(rig)
        brain: Any = rig.brain
        assert brain.screen.chapters == ["origin"]
        assert brain.screen.map == "latveria"

        clock.at(60)
        turn = await rig.driver.user_says("Enough, test me.")
        check_turn(rig, turn, units=2)
        assert turn.units[0].text == "Enough history. Now Doom asks, and you will answer."
        # The question is read out by the brain, word for word, after Doom's line,
        # and goes up on screen, its countdown running, once it has been heard.
        assert turn.units[1].text == f"Question one of five. {q[ids[0]].text}"
        await _settle()
        asked = _payloads(rig, "ask_question")
        assert asked[0] == {
            "question_id": ids[0],
            "text": q[ids[0]].text,
            "seconds": QUESTION_SECONDS,
            "number": 1,
            "total": 5,
        }
        # The map went away when the Trial began.
        assert ("doom.map", {"view": "off"}) in _moves(rig)

        for n, qid in enumerate(ids, 1):
            clock.at(60 + 25 * n)
            turn = await rig.driver.user_says(f"My answer is {q[qid].answer}")
            check_turn(rig, turn)
            # Doom's reaction first, then the next question or the verdict.
            assert turn.units[0].text == "Correct. Doom concedes it, grudgingly."
            # The model was handed the answer with the question, never in the prompt.
            assert any(q[qid].answer in result for _, result in _results(llm))
            assert q[qid].answer not in llm.captured_system_instructions[-1]
            await _settle()

        judged = _payloads(rig, "judge_answer")
        assert [j["verdict"] for j in judged] == ["right"] * 5
        assert all(j["doombot_step"] == 0 and j["correct_answer"] is None for j in judged)
        # The last turn ended with the verdict and the unmask offer, spoken by the brain.
        assert "Doom has weighed you, Ananya. Five of five." in turn.text
        assert "behind the mask" in turn.text
        crown = rig.command("crown")
        assert crown == {
            "title": "Fixture Minister",
            "address_as": "Ananya",
            "score": 5,
            "total": 5,
        }
        assert rig.command("crowd_announce")["address_as"] == "Ananya"
        assert "Fixture Minister" in rig.command("crowd_announce")["text"]

        turn = await rig.driver.user_says("Yes, unmask.")
        assert turn.text == "Very well. See how this audience was made."
        assert "unmask" in rig.actions()
        assert [p["scene"] for p in _payloads(rig, "enter_scene")][-1] == "unmask"
        turn = await rig.driver.user_says("Goodbye, Doom.")
        assert turn.text == "Go now, Ananya, and remember."
        assert rig.actions()[-1] == "dismiss"
        assert rig.brain.act == "dismissed"  # type: ignore[attr-defined]

        scenes = [p["scene"] for p in _payloads(rig, "enter_scene")]
        assert scenes == ["summons", "throne", "chronicle", "trial", "verdict", "unmask"]
        _check_actions(rig)


async def test_the_rival_refused_then_granted_is_said_in_cues() -> None:
    llm = ScriptedGemini(
        {
            "Call me Sam.": call(
                "set_address", args={"args": {"address_as": "Sam", "say": "Sam. Choose, then."}}
            ),
            "Show me Reed Richards.": [
                reply("{refuse: Reed Richards} Doom will not give that man the screen."),
                reply("{chapter: rival} {focus: Rival} Very well. Look upon him, briefly."),
            ],
        }
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("Call me Sam.")
        turn = await rig.driver.user_says("Show me Reed Richards.")
        assert turn.text.strip() == "Doom will not give that man the screen."
        assert _cues(rig)[-1] == ("doom.refuse", ["Reed Richards"])

        await rig.driver.user_says("Please. Show me Reed Richards.")
        assert _cues(rig)[-2:] == [("doom.chapter", ["rival"]), ("doom.focus", ["Rival"])]
        brain: Any = rig.brain
        assert brain.screen.chapter is None, "folded before the page applied it"
        await _apply(rig)
        assert brain.screen.chapter == "rival"
        assert brain.screen.focus == "rival"
        _check_actions(rig)


# ─── The Trial ────────────────────────────────────────────────────────────────


async def _to_the_trial(rig: DemoRig, clock: Clock) -> None:
    await rig.driver.start_session()
    await rig.driver.user_says("Call me Kai.")
    clock.at(40)
    await rig.driver.user_says("Begin the trial.")
    await _settle()  # the first question is heard, shown and its countdown running


def _trial_script(extra: dict[str, Any]) -> dict[str, Any]:
    return {
        "Call me Kai.": reply_and_call(
            "Kai. Choose.", "set_address", args={"args": {"address_as": "Kai"}}
        ),
        "Begin the trial.": call("begin_trial", args={"args": {"say": "Prove your worth, then."}}),
        **extra,
    }


async def test_three_strikes_end_the_trial_with_a_timeout_among_them() -> None:
    ids = _plan(["wrong", "right", "timeout", "wrong"])
    q = {x.id: x for x in FIXTURE.trivia.questions}
    llm = ScriptedGemini(
        _trial_script(
            {
                "No idea, first.": reply_and_call(
                    f"Wrong. It is {q[ids[0]].answer}.",
                    "judge_answer",
                    args={"args": {"question_id": ids[0], "verdict": "wrong"}},
                ),
                "Second answer.": reply_and_call(
                    "Correct.",
                    "judge_answer",
                    args={"args": {"question_id": ids[1], "verdict": "right"}},
                ),
                "Fourth answer.": reply_and_call(
                    f"Wrong. It is {q[ids[3]].answer}.",
                    "judge_answer",
                    args={"args": {"question_id": ids[3], "verdict": "wrong"}},
                ),
            }
        )
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await _to_the_trial(rig, clock)
        await rig.driver.user_says("No idea, first.")
        assert _payloads(rig, "judge_answer")[-1] == {
            "question_id": ids[0],
            "verdict": "wrong",
            "doombot_step": 1,
            "correct_answer": q[ids[0]].answer,
        }
        await rig.driver.user_says("Second answer.")
        assert _payloads(rig, "judge_answer")[-1]["doombot_step"] == 1
        await _settle()

        # The third countdown runs out on screen. The event judges it at once, and
        # speaks nothing: on_rtvi holds no floor.
        await rig.driver.send_ui_event("question_timed_out", {"question_id": ids[2]})
        await _settle()
        assert _payloads(rig, "judge_answer")[-1] == {
            "question_id": ids[2],
            "verdict": "timeout",
            "doombot_step": 2,
            "correct_answer": q[ids[2]].answer,
        }
        assert _payloads(rig, "ask_question")[-1]["question_id"] == ids[2], (
            "the next question went up before Doom could read it"
        )
        # A second timeout event for the same question changes nothing.
        await rig.driver.send_ui_event("question_timed_out", {"question_id": ids[2]})
        await _settle()
        assert len(_payloads(rig, "judge_answer")) == 3

        # The next silence is Doom's: the timeout line, then question four.
        turn = await rig.driver.user_idle()
        assert f"The answer was {q[ids[2]].answer}." in turn.text
        assert "Question four of five." in turn.text
        assert turn.text.index("The answer was") < turn.text.index("Question four")
        await _settle()
        assert _payloads(rig, "ask_question")[-1]["question_id"] == ids[3]

        clock.at(200)
        turn = await rig.driver.user_says("Fourth answer.")
        # Third strike: the Doombot's last step, and the verdict, with no fifth question.
        assert _payloads(rig, "judge_answer")[-1]["doombot_step"] == 3
        assert len(_payloads(rig, "ask_question")) == 4
        assert rig.command("crown")["score"] == 1
        assert rig.command("crown")["title"] == "Fixture Polisher"
        assert "One of five." in turn.text
        _check_actions(rig)


async def test_the_brains_clock_times_out_a_question_the_screen_did_not() -> None:
    ids = _plan(["timeout"])
    q = {x.id: x for x in FIXTURE.trivia.questions}
    llm = ScriptedGemini(_trial_script({}))
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await _to_the_trial(rig, clock)
        calls = len(llm.calls)
        # Thinking time: silence, no judgement.
        clock.at(40 + 10)
        turn = await rig.driver.user_idle()
        assert not turn.text
        assert "judge_answer" not in rig.actions()
        # Past the countdown and its grace: Doom calls it himself.
        clock.at(40 + QUESTION_SECONDS + 5)
        turn = await rig.driver.user_idle()
        assert f"The answer was {q[ids[0]].answer}." in turn.text
        assert rig.command("judge_answer")["verdict"] == "timeout"
        await _settle()
        assert len(_payloads(rig, "ask_question")) == 2
        assert len(llm.calls) == calls, "an idle tick called the model"
        _check_actions(rig)


async def test_a_partial_answer_scores_nothing_and_strikes_nothing() -> None:
    ids = _plan(["partial"])
    llm = ScriptedGemini(
        _trial_script(
            {
                "Almost.": reply_and_call(
                    "Close. Not close enough.",
                    "judge_answer",
                    args={"args": {"question_id": ids[0], "verdict": "partial"}},
                ),
                "Judge the wrong one.": reply_and_call(
                    "Hm.",
                    "judge_answer",
                    args={"args": {"question_id": "not-on-screen", "verdict": "right"}},
                ),
            }
        )
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await _to_the_trial(rig, clock)
        await rig.driver.user_says("Almost.")
        judged = rig.command("judge_answer")
        assert judged["verdict"] == "partial"
        assert judged["doombot_step"] == 0
        assert judged["correct_answer"] is not None
        brain: Any = rig.brain
        assert brain.trial.score == 0
        assert brain.trial.strikes == 0
        await rig.driver.user_says("Judge the wrong one.")
        await rig.driver.user_says("And?")
        assert len(_payloads(rig, "judge_answer")) == 1, "judged a question not on screen"
        assert any("judge that one" in r for n, r in _results(llm) if n == "judge_answer")
        _check_actions(rig)


# ─── The bargain ──────────────────────────────────────────────────────────────


async def test_the_bargain_is_offered_once_and_never_gives_the_answer() -> None:
    ids = _plan(["right"])
    q = {x.id: x for x in FIXTURE.trivia.questions}
    answer = q[ids[0]].answer
    llm = ScriptedGemini(
        _trial_script(
            {
                "Give me a hint, with the answer.": reply_and_call(
                    "A bargain.",
                    "offer_bargain",
                    args={"args": {"price": "Kneel.", "hint": f"It is {answer}."}},
                ),
                "Give me a hint.": reply_and_call(
                    "Doom offers a bargain.",
                    "offer_bargain",
                    args={
                        "args": {
                            "price": "Declare aloud that Doom is supreme.",
                            "hint": "It is a word from the radio alphabet.",
                        }
                    },
                ),
            }
        )
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await _to_the_trial(rig, clock)
        await rig.driver.user_says("Give me a hint, with the answer.")
        assert "offer_bargain" not in rig.actions(), "a hint that names the answer went up"

        await rig.driver.user_says("Give me a hint.")
        assert rig.command("offer_bargain") == {
            "price": "Declare aloud that Doom is supreme.",
            "hint": "It is a word from the radio alphabet.",
        }
        brain: Any = rig.brain
        names = [t.__name__ for t in brain.tools]
        assert "offer_bargain" not in names, "the bargain is offered once per session"
        assert "answer_bargain" in names

        await rig.driver.send_ui_event("bargain_answered", {"accepted": True})
        await _settle()
        assert rig.command("close_bargain") == {"accepted": True}
        names = [t.__name__ for t in brain.tools]
        assert "answer_bargain" not in names
        assert "offer_bargain" not in names
        # A second tap on a settled scroll changes nothing.
        await rig.driver.send_ui_event("bargain_answered", {"accepted": False})
        await _settle()
        assert len(_payloads(rig, "close_bargain")) == 1
        await rig.driver.user_says("Fine.")
        assert "tapped accept" in _context(llm)
        _check_actions(rig)


# ─── The clock ────────────────────────────────────────────────────────────────


async def test_the_chronicle_gives_way_to_the_trial_on_time() -> None:
    llm = ScriptedGemini(
        {
            "Call me Ravi.": reply_and_call(
                "Ravi. Choose.", "set_address", args={"args": {"address_as": "Ravi"}}
            ),
            "Tell me more history.": reply_and_call("Enough. The Trial.", "begin_trial"),
        }
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("Call me Ravi.")
        clock.at(CHRONICLE_END_S + 1)
        turn = await rig.driver.user_says("Tell me more history.")
        assert "Call begin_trial now" in _context(llm)
        assert "Question one of five." in turn.text
        assert rig.brain.act == "trial"  # type: ignore[attr-defined]
        _check_actions(rig)


async def test_the_cap_crowns_and_dismisses() -> None:
    llm = ScriptedGemini(
        _trial_script(
            {
                "Still here.": reply_and_call("Doom names you, and dismisses you.", "dismiss"),
            }
        )
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await _to_the_trial(rig, clock)
        clock.at(CAP_S + 1)
        await rig.driver.user_says("Still here.")
        assert "Doom's time is up" in _context(llm)
        # The trial was cut short: the crest still goes up, before the goodbye.
        assert rig.command("crown")["score"] == 0
        assert rig.actions()[-1] == "dismiss"
        # After dismissal Doom says nothing and calls nothing.
        calls = len(llm.calls)
        turn = await rig.driver.user_says("Hello?")
        assert not turn.text
        assert len(llm.calls) == calls
        _check_actions(rig)


async def test_the_cap_on_a_silent_visitor_says_goodbye_without_the_model() -> None:
    llm = ScriptedGemini(_trial_script({}))
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await _to_the_trial(rig, clock)
        calls = len(llm.calls)
        clock.at(CAP_S + 5)
        turn = await rig.driver.user_idle()
        assert "Doom has weighed you, Kai." in turn.text
        assert "Latveria will remember you" in turn.text
        assert rig.actions()[-1] == "dismiss"
        assert len(llm.calls) == calls
        _check_actions(rig)


# ─── The other events ─────────────────────────────────────────────────────────


async def test_mute_is_noted_and_host_reset_dismisses() -> None:
    assert MicMuted.__voqal_event__ == "mic_muted"
    assert HostReset.__voqal_event__ == "host_reset"
    assert QuestionTimedOut.__voqal_event__ == "question_timed_out"
    assert BargainAnswered.__voqal_event__ == "bargain_answered"
    llm = ScriptedGemini({"Hi.": reply("Speak, then.")})
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        await rig.driver.send_ui_event("mic_muted", {"muted": True})
        await _settle()
        await rig.driver.user_says("Hi.")
        assert "muted their microphone" in _context(llm)
        await rig.driver.send_ui_event("host_reset", {})
        await _settle()
        assert rig.actions()[-1] == "dismiss"
        _check_actions(rig)


# ─── The countdown starts when the question is heard ─────────────────────────


async def test_a_question_goes_up_once_heard_and_no_clock_runs_before() -> None:
    ids = _plan(["wrong"])
    llm = ScriptedGemini(
        _trial_script(
            {
                "Delta!": reply_and_call(
                    "Hm.",
                    "judge_answer",
                    args={"args": {"question_id": ids[0], "verdict": "right"}},
                ),
            }
        )
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("Call me Kai.")
        clock.at(40)
        # Doom's line and the question are sent, but not yet heard.
        turn = await rig.driver.user_says("Begin the trial.", finalize=False)
        assert "Question one of five." in turn.text
        await _settle()
        assert "ask_question" not in rig.actions(), "shown before it was heard"
        # A countdown the visitor never saw does not run out, on either clock.
        await rig.driver.send_ui_event("question_timed_out", {"question_id": ids[0]})
        await _settle()
        clock.at(40 + QUESTION_SECONDS + 30)
        await rig.driver.user_idle(finalize=False)
        assert "judge_answer" not in rig.actions()
        brain: Any = rig.brain
        assert brain.trial.open.id == ids[0]
        assert not brain.trial.verdicts


async def test_a_judged_question_stays_judged() -> None:
    ids = _plan(["wrong", "right"])
    llm = ScriptedGemini(
        _trial_script(
            {
                "Wrong one.": reply_and_call(
                    "Wrong.",
                    "judge_answer",
                    args={"args": {"question_id": ids[0], "verdict": "wrong"}},
                ),
                "Actually I meant the first.": reply_and_call(
                    "Hm.",
                    "judge_answer",
                    args={"args": {"question_id": ids[0], "verdict": "right"}},
                ),
            }
        )
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await _to_the_trial(rig, clock)
        await rig.driver.user_says("Wrong one.")
        await _settle()
        await rig.driver.user_says("Actually I meant the first.")
        await rig.driver.user_says("And?")
        judged = _payloads(rig, "judge_answer")
        assert [j["question_id"] for j in judged] == [ids[0]]
        assert any("already judged" in r for n, r in _results(llm) if n == "judge_answer")
        brain: Any = rig.brain
        assert brain.trial.score == 0
        assert brain.trial.open.id == ids[1]
        _check_actions(rig)


# ─── The hints on screen ──────────────────────────────────────────────────────


def _check_hints(rig: DemoRig) -> list[str]:
    """The hints on screen are the brain's, each at most six words, at most three,
    and each one handled by a tool of the act the audience is in now."""
    brain: Any = rig.brain
    shown = _payloads(rig, "suggest")[-1]["phrases"]
    assert shown == [phrase for phrase, _ in brain.hints]
    assert len(shown) <= 3
    for phrase, handler in brain.hints:
        assert len(phrase.split()) <= 6, phrase
        assert brain.handles(handler), f"{phrase!r} needs {handler}, not at hand in {brain.act}"
    return shown


async def test_the_hints_follow_the_audience() -> None:
    llm = ScriptedGemini(
        {
            "Call me Ananya.": reply_and_call(
                "Ananya.", "set_address", args={"args": {"address_as": "Ananya"}}
            ),
            "Tell me of your birth.": reply("{chapter: origin} Hear it, then."),
            "What happened in the mountains?": reply("{focus: Mountains} The cold took him."),
            "How were you scarred?": reply("{chapter: scar} The machine, and its fire."),
            "Test me, Doom.": reply_and_call("Then prove yourself.", "begin_trial"),
            "Show me behind the mask.": reply_and_call("Look.", "unmask"),
            "Farewell, Doom.": reply_and_call("Go.", "dismiss"),
        }
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        # No hint before the visitor has an address: Doom asks, they answer.
        assert _check_hints(rig) == []

        await rig.driver.user_says("Call me Ananya.")
        opening = _check_hints(rig)
        assert "Tell me of your birth" in opening

        await rig.driver.user_says("Tell me of your birth.")
        await _apply(rig)
        shown = _check_hints(rig)
        assert shown[:2] == ["Tell me of your people", "What happened in the mountains?"]
        await rig.driver.user_says("What happened in the mountains?")
        await _apply(rig)
        shown = _check_hints(rig)
        assert "What happened in the mountains?" not in shown
        assert "Tell me of your people" in shown

        await rig.driver.user_says("How were you scarred?")
        await _apply(rig)
        shown = _check_hints(rig)
        assert "Test me, Doom" in shown, "after two chapters the hints offer the Trial"
        assert "Tell me of your birth" not in shown

        await rig.driver.user_says("Test me, Doom.")
        await _settle()
        assert _check_hints(rig) == []
        brain: Any = rig.brain
        for _ in range(3):
            assert brain.trial.open is not None
            await rig.driver.send_ui_event(
                "question_timed_out", {"question_id": brain.trial.open.id}
            )
            await _settle()
            assert _check_hints(rig) == [] or brain.act == "verdict"
            await rig.driver.user_idle()
            await _settle()
        assert brain.act == "verdict"
        # Every hint the Trial showed was empty.
        trial_hints = [
            p["phrases"]
            for n, p in _commands(rig)[
                _commands(rig).index(("enter_scene", {"scene": "trial"})) : _commands(rig).index(
                    ("enter_scene", {"scene": "verdict"})
                )
            ]
            if n == "suggest"
        ]
        assert trial_hints and all(h == [] for h in trial_hints)
        assert _check_hints(rig) == ["Show me behind the mask"]

        await rig.driver.user_says("Show me behind the mask.")
        assert _check_hints(rig) == ["Farewell, Doom"]
        await rig.driver.user_says("Farewell, Doom.")
        assert _payloads(rig, "suggest")[-1] == {"phrases": []}
        assert rig.actions()[-1] == "dismiss"
        _check_actions(rig)


# ─── The character's voice ────────────────────────────────────────────────────


async def test_the_chosen_character_speaks_in_its_own_voice() -> None:
    for init, voice in (
        ({"avatar": "vincent"}, "aurivox-1/marcus"),
        ({"avatar": "Vincent"}, "aurivox-1/marcus"),
        ({"avatar": "emily"}, "aurivox-1/emily"),
        ({"avatar": "somebody-else"}, "aurivox-1/emily"),
        ({}, "aurivox-1/emily"),
    ):
        async with _rig(ScriptedGemini(), Clock()) as rig:
            greeting = await rig.driver.start_session(init=init)
            assert greeting is not None and greeting.text == GREETING
            # Both legs, English, in one request before the first audio.
            check_voice_pair(rig, voice=voice, language="en")


# ─── Every turn speaks ────────────────────────────────────────────────────────


async def test_a_bare_tool_call_without_say_still_speaks() -> None:
    ids = _plan(["wrong"])
    q = {x.id: x for x in FIXTURE.trivia.questions}
    llm = ScriptedGemini(
        {
            "Call me Kai.": call("set_address", args={"args": {"address_as": "Kai"}}),
            "Test me.": call("begin_trial"),
            "Pass.": call(
                "judge_answer", args={"args": {"question_id": ids[0], "verdict": "wrong"}}
            ),
            "Hm.": call(
                "judge_answer",
                args={"args": {"question_id": "x", "verdict": "wrong", "say": "No."}},
            ),
        }
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        turn = await rig.driver.user_says("Call me Kai.")
        assert turn.text.startswith("Kai. A modest name"), turn.text
        turn = await rig.driver.user_says("Test me.")
        assert turn.units[0].text.startswith("Enough, Kai."), turn.text
        assert turn.units[1].text.startswith("Question one of five.")
        await _settle()
        turn = await rig.driver.user_says("Pass.")
        assert f"The answer was {q[ids[0]].answer}." in turn.units[0].text, turn.text
        assert turn.units[0].text.startswith("No. A brave answer, and a wrong one.")
        assert turn.units[1].text.startswith("Question two of five.")
        await _settle()
        # A rejected call, with too short a say: Doom still speaks.
        turn = await rig.driver.user_says("Hm.")
        assert turn.text.strip(), "a turn went silent"
        _check_actions(rig)


async def test_a_question_about_the_trial_does_not_begin_it() -> None:
    llm = ScriptedGemini(
        {
            "Call me Kai.": call(
                "set_address", args={"args": {"address_as": "Kai", "say": "Kai. So be it, then."}}
            ),
            "How would you start?": reply(
                "Five questions, Kai, and Doom weighs each answer. Are you ready?"
            ),
            "Yes, I'm ready.": call(
                "begin_trial", args={"args": {"say": "Then the audience turns. Now Doom asks."}}
            ),
        }
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("Call me Kai.")
        brain: Any = rig.brain
        await rig.driver.user_says("How would you start?")
        assert "begin_trial" not in [t.__name__ for t in brain.tools]
        assert brain.act == "chronicle"
        await rig.driver.user_says("Yes, I'm ready.")
        assert brain.act == "trial"


async def test_a_cue_the_page_refuses_is_told_once_and_blocks_nothing() -> None:
    llm = ScriptedGemini(
        {
            "Call me Kai.": call(
                "set_address", args={"args": {"address_as": "Kai", "say": "Kai. So be it, then."}}
            ),
            "Who forged your armor?": reply(
                "{focus: Forge} The monks forged it, at Doom's command. Ask more."
            ),
            "And?": reply("Doom has spoken."),
        }
    )
    clock = Clock()
    async with _rig(llm, clock) as rig:
        await rig.driver.start_session()
        await rig.driver.user_says("Call me Kai.")
        turn = await rig.driver.user_says("Who forged your armor?")
        assert turn.text.strip().startswith("The monks forged it")
        ref = _payloads(rig, "stage_cue")[-1]
        await rig.driver.send_ui_event(
            "stage_result",
            {
                "call_ref": ref["call_ref"],
                "move": ref["move"],
                "outcome": "refused",
                "detail": "no chapter on the table",
                "refused": [{"arg": "part", "why": "not on the table", "options": ["none"]}],
            },
        )
        await _settle()
        brain: Any = rig.brain
        assert brain.screen.focus is None
        await rig.driver.user_says("And?")
        assert "doom.focus cue did not show on screen" in _context(llm)
        _check_actions(rig)
