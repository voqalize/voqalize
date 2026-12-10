"""The owner's first live audience on dev (session 4d7fbce6), replayed.

What went wrong there, read off the call record: the first question timed out on
screen; the brain judged the timeout and put the second question up, but the
model was never told the second question's id (the timeout path dropped the
brief), so when the visitor said "Miles Morales" the model judged with the only
id it knew and the brain refused it: the right answer never counted. The second
countdown then ran out on screen, the third question was opened but not yet read,
and the brain's own clock (still holding the *second* question's start) timed the
unread third question out at once: a third strike, the verdict with a score of
zero, then a stale "the answer was Miles Morales", and the third question read
after the verdict.

This test plays the same visitor at the same times (fake clock), with screen
timeout events where the record has them, against a model that does what the
real one could: it judges with the latest question id it has been told. It only
imports what both the original and the fixed brain export, so it can be run
against either.

Run: ``cd demos && uv run pytest tests/test_doom_replay.py -q``
"""

from __future__ import annotations

import asyncio
import random
import re
from pathlib import Path
from typing import Any

from google.genai import types
from voqalize_demos.discovery import discover
from voqalize_demos.testing import Reply, ScriptedGemini, reply, reply_and_call

from ._harness import demo_from

discover()

from voqalize_demos._loaded.doom.brain import DoomBrain  # noqa: E402
from voqalize_demos._loaded.doom.content import load_content  # noqa: E402

FIXTURE = load_content(Path(__file__).parent / "fixtures" / "doom")
_ID = re.compile(r"\bfx\d\d\b")


class Clock:
    def __init__(self) -> None:
        self.now = 1000.0

    def __call__(self) -> float:
        return self.now

    def at(self, elapsed: float) -> None:
        self.now = 1000.0 + elapsed


class JudgingModel(ScriptedGemini):
    """A scripted model that judges with the latest question id named anywhere in
    its context, as the real model can only use an id it has been given. A judge
    turn when ``judge_answer`` is not declared (the Trial is over) is just its line."""

    def __init__(self, script: dict[str, Any], judges: dict[str, tuple[str, str]]) -> None:
        super().__init__(script)
        self._judges = judges
        self._declared: set[str] = set()

    def _reply(self, key: str, config: types.GenerateContentConfig) -> Any:
        self._declared = {fn.__name__ for fn in (config.tools or []) if callable(fn)}
        return super()._reply(key, config)

    def _latest_id(self) -> str | None:
        found: list[str] = []
        for content in self.calls[-1].contents:
            for part in content.parts or []:
                if part.text:
                    found += _ID.findall(part.text)
                if part.function_response is not None:
                    found += _ID.findall(str((part.function_response.response or {}).get("result")))
        return found[-1] if found else None

    def _key(self, texts: list[str]) -> str:
        """The newest user text either half of the script knows."""
        known = (t for t in texts if t in self._judges or self._cursor(t) is not None)
        return next(known, texts[0] if texts else "")

    def _next(self, key: str) -> Reply:
        judge = self._judges.get(key)
        if judge is None:
            return super()._next(key)
        verdict, line = judge
        qid = self._latest_id()
        if "judge_answer" not in self._declared or qid is None:
            return reply(line)
        return reply_and_call(
            line, "judge_answer", args={"args": {"question_id": qid, "verdict": verdict}}
        )


def _commands(rig: Any, name: str) -> list[dict[str, Any]]:
    return [
        dict(c.get("payload") or {}) for c in rig.driver.ui_commands if c.get("command") == name
    ]


async def _settle() -> None:
    await asyncio.sleep(0.1)


async def test_the_first_dev_session_replayed() -> None:
    llm = JudgingModel(
        {
            "And my name is Abhishek.": reply_and_call(
                "Abhishek. Doom will remember it.",
                "set_address",
                args={"args": {"address_as": "Abhishek"}},
            ),
            "Can you choose one for me?": reply_and_call(
                "Then Doom begins at the beginning.",
                "show_chapter",
                args={"args": {"chapter_id": "origin"}},
            ),
            "Can you tell me more about this?": reply_and_call(
                "The mountains, then.", "focus", args={"args": {"part_id": "mountains"}}
            ),
            "Okay, that's all.": reply_and_call(
                "Enough history, Abhishek. Now you prove your worth.", "begin_trial"
            ),
            "Sorry, Doom. I don't know the answer.": reply_and_call(
                "Time waits for no one, Abhishek.",
                "set_mood",
                args={"args": {"anger": 0.2, "amusement": 0.1, "respect": 0.0}},
            ),
            "Yes, I would like to see what lies behind the mask.": reply_and_call(
                "Then look.", "unmask"
            ),
        },
        judges={
            "Miles Morales.": ("right", "A correct answer. Doom concedes it."),
            "The elastic man.": ("wrong", "Incorrect."),
            "Okay.": ("wrong", "Silence is no answer."),
        },
    )
    clock = Clock()
    spoken: list[str] = []

    def heard(turn: Any) -> None:
        if turn is not None:
            spoken.extend(u.text for u in turn.units if u.spoke)

    async with demo_from(
        "doom",
        lambda: DoomBrain(
            client=llm,  # type: ignore[arg-type]
            content=FIXTURE,
            clock=clock,
            rng=random.Random(7),
        ),
    ) as rig:
        clock.at(0)
        heard(await rig.driver.start_session())
        for at, said in (
            (18, "And my name is Abhishek."),
            (34, "Can you choose one for me?"),
            (53, "Can you tell me more about this?"),
            (73, "Okay, that's all."),
        ):
            clock.at(at)
            heard(await rig.driver.user_says(said))
        await _settle()

        # 95 s: the first countdown runs out on screen.
        clock.at(95)
        asked = _commands(rig, "ask_question")
        await rig.driver.send_ui_event(
            "question_timed_out", {"question_id": asked[-1]["question_id"]}
        )
        await _settle()

        clock.at(108)
        heard(await rig.driver.user_says("Sorry, Doom. I don't know the answer."))
        await _settle()
        clock.at(124)
        heard(await rig.driver.user_says("Miles Morales."))
        await _settle()

        # 131 s: the screen reports the second question's countdown (stale, if it
        # was judged), then the floor falls silent at 134 s.
        clock.at(131)
        second = next(a for a in _commands(rig, "ask_question") if a["number"] == 2)
        await rig.driver.send_ui_event("question_timed_out", {"question_id": second["question_id"]})
        await _settle()
        clock.at(134)
        heard(await rig.driver.user_idle())
        await _settle()

        for at, said in (
            (161, "The elastic man."),
            (174, "Okay."),
            (187, "Yes, I would like to see what lies behind the mask."),
        ):
            clock.at(at)
            heard(await rig.driver.user_says(said))
            await _settle()

        brain: Any = rig.brain
        questions = {q.id: q for q in FIXTURE.trivia.questions}
        asked = _commands(rig, "ask_question")
        judged = _commands(rig, "judge_answer")
        crowns = _commands(rig, "crown")

        # The right answer counted.
        verdict_on_second = [
            j["verdict"] for j in judged if j["question_id"] == second["question_id"]
        ]
        assert verdict_on_second == ["right"], (
            f"Miles Morales was not scored: {verdict_on_second}; judged {judged}"
        )
        rights = sum(1 for j in judged if j["verdict"] == "right")
        assert len(crowns) == 1, f"crowned {len(crowns)} times"
        assert crowns[0]["score"] == rights == brain.trial.score == 1

        # Questions in order, each asked once, each judged once, after it was asked.
        assert [a["number"] for a in asked] == list(range(1, len(asked) + 1)), asked
        ids = [a["question_id"] for a in asked]
        assert len(set(ids)) == len(ids)
        assert [j["question_id"] for j in judged] == ids, (ids, judged)
        order = [
            (c.get("command"), (c.get("payload") or {}).get("question_id"))
            for c in rig.driver.ui_commands
        ]
        for qid in ids:
            assert order.index(("ask_question", qid)) < order.index(("judge_answer", qid))

        # Nothing said out of order: each question is read before its answer is
        # spoken, the verdict is spoken once, after the last question, and no
        # question follows it.
        def first(pred: Any) -> int:
            return next((i for i, text in enumerate(spoken) if pred(text)), -1)

        for qid in ids:
            q = questions[qid]
            read = first(lambda t, q=q: q.text in t)
            told = first(lambda t, q=q: q.answer in t)
            assert read >= 0, f"{qid} was never read aloud: {spoken}"
            assert told == -1 or told > read, (
                f"{qid}'s answer was spoken before it was read: {spoken}"
            )
        verdicts = [i for i, t in enumerate(spoken) if "Doom names you Fixture" in t]
        assert len(verdicts) == 1, f"the verdict was spoken {len(verdicts)} times: {spoken}"
        last_read = max(first(lambda t, q=questions[qid]: q.text in t) for qid in ids)
        assert verdicts[0] > last_read, f"a question was read after the verdict: {spoken}"
        assert "unmask" in rig.actions()
