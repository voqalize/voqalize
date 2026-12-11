"""The owner's second live audience on dev (session eba226bf), replayed.

What the call record shows: in almost every turn the model wrote a tool call and
no words (10 to 29 output tokens, its first output the call itself), so the
visitor heard only the brain's fallback for that call: "Observe, and remember."
for "Who forged your armor?" and for "Why do you wear the iron mask?", a canned
chapter line that answered something else for "How were you scarred?", and in
the Trial no reaction at all to any answer, only the next question. "How would
you start?" began the Trial.

This test plays the same visitor at the same times, against a model that does
what the real one did with the tools it is given: where the brain offers a
visual tool (show_chapter, focus), it calls it and says nothing, as in the
record; where the Chronicle has no tool, it answers in words with cues; it calls
begin_trial whenever it is offered; and it judges with ``say`` (empty once, to
prove the written reaction). One line is added that the session did not have,
the visitor saying they are ready, since the fixed brain will not start the Trial
on "How would you start?". It imports only what both brains export, so it runs
against either.

Run: ``cd demos && uv run pytest tests/test_doom_replay_second.py -q``
"""

from __future__ import annotations

import asyncio
import random
import re
from collections.abc import Callable
from pathlib import Path
from typing import Any

from google.genai import types
from voqalize_demos.discovery import discover
from voqalize_demos.testing import Reply, ScriptedGemini, call, reply

from ._harness import demo_from

discover()

from voqalize_demos._loaded.doom.brain import DoomBrain  # noqa: E402
from voqalize_demos._loaded.doom.content import load_content  # noqa: E402

FIXTURE = load_content(Path(__file__).parent / "fixtures" / "doom")
_ID = re.compile(r"\bfx\d\d\b")

#: A turn of the scripted model: what it writes, given the tools it was offered
#: and the latest question id in its context.
Step = Callable[[set[str], str | None], Reply]


class Clock:
    def __init__(self) -> None:
        self.now = 1000.0

    def __call__(self) -> float:
        return self.now

    def at(self, elapsed: float) -> None:
        self.now = 1000.0 + elapsed


class RecordedModel(ScriptedGemini):
    """Answers each user line with a :data:`Step`, which sees the declared tools."""

    def __init__(self, steps: dict[str, Step]) -> None:
        super().__init__({})
        self._steps = steps
        self._declared: set[str] = set()

    def _reply(self, key: str, config: types.GenerateContentConfig) -> Any:
        self._declared = {fn.__name__ for fn in (config.tools or []) if callable(fn)}
        return super()._reply(key, config)

    def _key(self, texts: list[str]) -> str:
        return next((t for t in texts if t in self._steps), texts[0] if texts else "")

    def _latest_id(self) -> str | None:
        found: list[str] = []
        for content in self.calls[-1].contents:
            for part in content.parts or []:
                if part.text:
                    found += _ID.findall(part.text)
                if part.function_response is not None:
                    found += _ID.findall(str((part.function_response.response or {}).get("result")))
        return found[-1] if found else None

    def _next(self, key: str) -> Reply:
        step = self._steps.get(key)
        if step is None:
            return reply("Doom hears you.")
        return step(self._declared, self._latest_id())


def _visual(tool: str, args: dict[str, Any], answer: str) -> Step:
    """The record's bare visual call where the brain offers that tool; else the
    answer in words."""

    def step(declared: set[str], _qid: str | None) -> Reply:
        return call(tool, args={"args": args}) if tool in declared else reply(answer)

    return step


def _judge(verdict: str, say: str, answer: str) -> Step:
    def step(declared: set[str], qid: str | None) -> Reply:
        if "judge_answer" not in declared or qid is None:
            return reply(say or "Hm.")
        return call(
            "judge_answer",
            args={"args": {"question_id": qid, "answer": answer, "verdict": verdict, "say": say}},
        )

    return step


def _begin(say: str, otherwise: str) -> Step:
    def step(declared: set[str], _qid: str | None) -> Reply:
        if "begin_trial" not in declared:
            return reply(otherwise)
        # The merged brain's begin_trial takes no arguments.
        return call("begin_trial", args={"args": {"say": say}}) if say else call("begin_trial")

    return step


MASK = (
    "{chapter: mask} Disgraced, Doom climbed the Himalayas for months and fell at the gates of "
    "a hidden temple. The monks nursed him, and in five years he surpassed them all. "
    "Ask Doom who forged his armor, or why he wears the iron mask."
)
FORGE = (
    "{focus: Forge} The monks forged it, visitor, at Doom's command, armor and an iron mask "
    "to hide his face from a world unworthy of it. They had made him their master. "
    "Does it surprise you that holy men would arm a conqueror?"
)
WEAR = (
    "{focus: Mask} Doom put that mask on before the metal had cooled, and did not flinch. "
    "Pain is a small price for a destiny. The face beneath is Doom's affair alone. "
    "Would you have waited for it to cool?"
)
SCAR = (
    "{chapter: scar} {focus: Machine} Doom built a machine to reach his mother's soul. "
    "Richards claimed the calculations were wrong; Doom did not listen. {focus: Flare} "
    "It exploded in his face. Ask Doom what became of Richards, or of the machine."
)
START = (
    "The Trial, visitor: five questions, and Doom will weigh every answer. "
    "Tell Doom when you are ready to be tested."
)
TRANSITION = (
    "You have asked Doom more questions than Richards has had failures. "
    "Enough. Now Doom asks, and you will answer."
)


async def _settle() -> None:
    await asyncio.sleep(0.1)


async def test_the_second_dev_session_replayed() -> None:
    llm = RecordedModel(
        {
            # The record's set_address, where a brain still offers it; this brain
            # asks no name, so the visitor's name is a Chronicle turn told in words.
            "Yeah, my name is Abhishek.": _visual(
                "set_address",
                {
                    "address_as": "Abhishek",
                    "say": "Abhishek. Doom will remember it. The Chronicle lies open.",
                },
                "Doom did not ask, petitioner. The Chronicle lies open: his birth, his scar, "
                "his mask.",
            ),
            "Tell me about the mask.": _visual("show_chapter", {"chapter_id": "mask"}, MASK),
            "Who forged your armor?": _visual("focus", {"part_id": "forge"}, FORGE),
            "Why do you wear the iron mask?": _visual("focus", {"part_id": "mask"}, WEAR),
            "How were you scarred?": _visual("show_chapter", {"chapter_id": "scar"}, SCAR),
            "How would you start?": _begin("", START),
            "Fine. Test me, Doom.": _begin(TRANSITION, "Doom is listening."),
            "five infinity stones": _judge(
                "wrong", "No. Doom expected more. Rise.", "five infinity stones"
            ),
            "I don't know.": _judge("wrong", "", "I don't know"),
            "They went to a different universe, and where they were, uh, kind of, uh, hit "
            "with radiation and they gained their powers.": _judge(
                "right",
                "Correct. Doom did not expect that, and Doom is rarely surprised.",
                "a different universe, hit with radiation",
            ),
            "the brainstorm.": _judge(
                "wrong", "No, and that is your third failure.", "the brainstorm"
            ),
        }
    )
    clock = Clock()
    turns: dict[str, Any] = {}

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
        await rig.driver.start_session()
        for at, said in (
            (16.6, "Yeah, my name is Abhishek."),
            (29.0, "Tell me about the mask."),
            (43.2, "Who forged your armor?"),
            (50.8, "Why do you wear the iron mask?"),
            (64.9, "How were you scarred?"),
            (79.7, "How would you start?"),
            (85.0, "Fine. Test me, Doom."),
            (91.2, "five infinity stones"),
            (100.3, "I don't know."),
            (
                114.8,
                "They went to a different universe, and where they were, uh, kind of, uh, hit "
                "with radiation and they gained their powers.",
            ),
            (125.0, "the brainstorm."),
        ):
            clock.at(at)
            scenes_before = [
                c["payload"]["scene"]
                for c in rig.driver.ui_commands
                if c.get("command") == "enter_scene"
            ]
            turn = await rig.driver.user_says(said)
            await _settle()
            turns[said] = (turn, scenes_before)

        def text(said: str) -> str:
            return turns[said][0].text

        def units(said: str) -> list[str]:
            return [u.text for u in turns[said][0].units if u.spoke]

        # Every turn speaks.
        silent = [said for said, (turn, _) in turns.items() if not turn.text.strip()]
        assert not silent, f"turns with nothing spoken: {silent}"

        # The Chronicle's questions are answered, not pointed at.
        for said in (
            "Tell me about the mask.",
            "Who forged your armor?",
            "Why do you wear the iron mask?",
            "How were you scarred?",
        ):
            heard = text(said)
            assert "Observe" not in heard, f"{said!r} got {heard!r}"
            assert len(heard.split()) >= 15, f"{said!r} got no answer: {heard!r}"
            assert "{" not in heard, f"a cue was spoken: {heard!r}"
        assert "forged" in text("Who forged your armor?")
        assert "exploded" in text("How were you scarred?"), "the scar was not told"
        # Their cues moved the hall as they were spoken.
        cued = [
            (c["payload"]["move"], c["payload"]["args"])
            for c in rig.driver.ui_commands
            if c.get("command") == "stage_cue"
        ]
        for want in (
            ("doom.chapter", ["mask"]),
            ("doom.focus", ["Forge"]),
            ("doom.focus", ["Mask"]),
            ("doom.chapter", ["scar"]),
        ):
            assert want in cued, f"{want} was not cued: {cued}"

        # "How would you start?" is answered, not obeyed.
        scenes = [
            c["payload"]["scene"]
            for c in rig.driver.ui_commands
            if c.get("command") == "enter_scene"
        ]
        assert "trial" not in turns["Fine. Test me, Doom."][1], (
            "the Trial began before the visitor was ready"
        )
        assert "trial" in scenes

        # The switch to the Trial: Doom's sardonic line, then the first question.
        ready = units("Fine. Test me, Doom.")
        assert ready[0].startswith("You have asked Doom more questions"), ready
        assert any(u.startswith("Question one of five.") for u in ready[1:]), ready

        # Every judgement: a reaction first, then the next question (or the verdict).
        questions = {q.text: q for q in FIXTURE.trivia.questions}
        for said in (
            "five infinity stones",
            "I don't know.",
            "They went to a different universe, and where they were, uh, kind of, uh, hit "
            "with radiation and they gained their powers.",
            "the brainstorm.",
        ):
            spoken = units(said)
            assert spoken, f"{said!r}: nothing spoken"
            assert not spoken[0].startswith("Question"), (
                f"{said!r}: the next question came with no reaction: {spoken}"
            )
            assert len(spoken) >= 2, f"{said!r}: no question or verdict after: {spoken}"
        # The empty say: Doom's written reaction, with the answer.
        dont_know = units("I don't know.")[0]
        assert "The answer was" in dont_know, dont_know
        assert any(q.answer in dont_know for q in questions.values())
        assert "Doom has weighed you" in text("the brainstorm.")
