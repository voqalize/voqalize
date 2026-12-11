"""The Trial's rules and the content Doom reads, without a socket.

``trial.py`` decides the next question, the score and the strikes in Python; the
content loader holds the three files to the schema the screen and the prompt need.
The real content is checked too, when it is in the tree.

Run: ``cd demos && uv run pytest tests/test_doom_*.py -q``
"""

from __future__ import annotations

import copy
import json
import random
import re
from pathlib import Path

import pytest
from pydantic import ValidationError
from voqalize_demos.discovery import discover

discover()

from voqalize_demos._loaded.doom.content import (  # noqa: E402
    CONTENT_DIR,
    Chronicle,
    Question,
    Titles,
    load_content,
)
from voqalize_demos._loaded.doom.prompts import (  # noqa: E402
    GREETING,
    farewell_line,
    floor_line,
    judge_line,
    question_line,
    system_instruction,
    timeout_line,
    transition_line,
    unmask_line,
    unmask_offer_line,
    verdict_line,
)
from voqalize_demos._loaded.doom.stage_gen import SPEC  # noqa: E402
from voqalize_demos._loaded.doom.trial import Trial  # noqa: E402

FIXTURE_DIR = Path(__file__).parent / "fixtures" / "doom"
FIXTURE = load_content(FIXTURE_DIR)


def _q(qid: str, difficulty: int, topic: str = "lore") -> Question:
    return Question(
        id=qid,
        difficulty=difficulty,
        topic=topic,  # type: ignore[arg-type]
        text=f"{qid}?",
        answer=qid,
        source_url="https://example.com",
    )


def test_difficulty_starts_with_a_warm_up_and_follows_the_answers() -> None:
    bank = [
        _q(f"d{d}-{i}", d, t) for d in (1, 2, 3) for i, t in enumerate(("lore", "doom", "avengers"))
    ]
    trial = Trial(bank=bank, rng=random.Random(0))
    first = trial.next_question()
    assert first is not None
    assert first.difficulty == 1, "the first question is the warm-up"
    trial.judge("right")
    second = trial.next_question()
    assert second is not None
    assert second.difficulty == 2
    assert second.topic != first.topic or all(q.topic == first.topic for q in bank)
    trial.judge("right")
    third = trial.next_question()
    assert third is not None
    assert third.difficulty == 3
    trial.judge("wrong")
    fourth = trial.next_question()
    assert fourth is not None
    assert fourth.difficulty == 2
    trial.judge("partial")
    fifth = trial.next_question()
    assert fifth is not None
    assert fifth.difficulty == 2
    assert len({q.id for q in trial.asked}) == 5, "a question was asked twice"
    assert trial.was_judged(first.id)
    assert not trial.was_judged(fifth.id)


def test_score_strikes_and_the_end() -> None:
    trial = Trial(bank=list(FIXTURE.trivia.questions), rng=random.Random(1))
    verdicts = ["right", "timeout", "partial", "wrong", "right"]
    steps = []
    for verdict in verdicts:
        assert trial.next_question() is not None
        steps.append(trial.judge(verdict).doombot_step)  # type: ignore[arg-type]
    assert steps == [0, 1, 1, 2, 2]
    assert trial.score == 2
    assert trial.over
    assert trial.next_question() is None


def test_three_strikes_end_the_trial_early() -> None:
    trial = Trial(bank=list(FIXTURE.trivia.questions), rng=random.Random(2))
    for _ in range(3):
        trial.next_question()
        judged = trial.judge("wrong")
    assert judged.over
    assert judged.doombot_step == 3
    assert trial.next_question() is None
    assert len(trial.asked) == 3


def test_one_question_open_at_a_time_and_judging_needs_one() -> None:
    trial = Trial(bank=list(FIXTURE.trivia.questions), rng=random.Random(3))
    with pytest.raises(ValueError, match="no question is open"):
        trial.judge("right")
    assert trial.next_question() is not None
    assert trial.next_question() is None
    trial.close()
    trial.judge("right")
    assert trial.over


def test_the_fixture_matches_the_real_shapes() -> None:
    assert len(FIXTURE.chronicle.chapters) == 6
    assert FIXTURE.titles.for_score(0).title
    assert FIXTURE.titles.for_score(5).crowning


@pytest.mark.skipif(not (CONTENT_DIR / "trivia.json").is_file(), reason="content not merged yet")
def test_the_real_content_loads() -> None:
    content = load_content(CONTENT_DIR)
    assert len(content.trivia.questions) >= 5
    for score in range(6):
        assert content.titles.for_score(score).crowning


def test_a_chapter_with_the_wrong_parts_is_refused() -> None:
    raw = json.loads((FIXTURE_DIR / "chronicle.json").read_text())
    broken = copy.deepcopy(raw)
    broken["chapters"][0]["parts"][0]["id"] = "castle"
    with pytest.raises(ValidationError, match="the screen draws"):
        Chronicle.model_validate(broken)
    missing = copy.deepcopy(raw)
    missing["chapters"].pop()
    with pytest.raises(ValidationError, match="expected"):
        Chronicle.model_validate(missing)


#: Trivia removed on 2026-12-11: answers hard to say aloud or for speech
#: recognition to catch (content/SOURCES.md).
REMOVED_TRIVIA = {"av02", "av07", "av12", "av13", "av14", "lo08", "dm06", "dm11"}


def test_the_unsayable_questions_are_gone_and_the_bank_still_loads() -> None:
    raw = json.loads((CONTENT_DIR / "trivia.json").read_text())
    ids = [q["id"] for q in raw["questions"]]
    assert not REMOVED_TRIVIA & set(ids), sorted(REMOVED_TRIVIA & set(ids))
    assert len(ids) == len(set(ids)), "a question id appears twice"
    # The bank validates, and still runs a full Trial at every difficulty.
    content = load_content(CONTENT_DIR)
    loaded = {q.id for q in content.trivia.questions}
    assert loaded == set(ids)
    for difficulty in (1, 2, 3):
        assert any(q.difficulty == difficulty for q in content.trivia.questions), difficulty
    trial = Trial(bank=list(content.trivia.questions), rng=random.Random(0))
    for _ in range(5):
        question = trial.next_question()
        assert question is not None and question.id not in REMOVED_TRIVIA
        trial.judge("right")
    assert trial.over and trial.score == 5


def test_titles_need_one_band_per_score() -> None:
    raw = json.loads((FIXTURE_DIR / "titles.json").read_text())
    raw["bands"].pop()
    with pytest.raises(ValidationError, match="one each"):
        Titles.model_validate(raw)


def test_the_prompt_carries_the_chronicle_and_no_trial_answer() -> None:
    prompt = system_instruction(FIXTURE.chronicle)
    for chapter in FIXTURE.chronicle.chapters:
        for fact in chapter.facts:
            assert fact.text in prompt
    for question in FIXTURE.trivia.questions:
        assert question.text not in prompt
    assert 'Doom speaks of himself as "Doom"' in prompt
    assert "never cruel" in prompt
    # Doom leads, and asks nothing about the visitor.
    assert "Never ask the visitor's name" in prompt
    assert "set_address" not in prompt
    assert "ends with a hook" in prompt
    assert '"I don\'t know", a pass or giving up is wrong' in prompt


def test_the_prompt_teaches_every_cue_and_the_say_argument() -> None:
    prompt = system_instruction(FIXTURE.chronicle, None, SPEC.prompt_lines())
    for line in SPEC.prompt_lines():
        assert line in prompt
    assert "Never answer with a tool call alone" in prompt
    assert "Answering a question needs no tool" in prompt
    assert "`say`" in prompt
    # Each chapter and thread is named with its exact cue.
    for chapter in FIXTURE.chronicle.chapters:
        assert f"{{chapter: {chapter.id}}}" in prompt
        for part in chapter.parts:
            assert f"{{focus: {part.id.capitalize()}}}" in prompt
    assert "It does not begin the Trial" in prompt


def test_the_prompt_teaches_doom_s_five_sarcastic_habits() -> None:
    prompt = system_instruction(FIXTURE.chronicle)
    for habit in (
        "Insults disguised as observations",
        "Deliberately provokes Reed Richards",
        "Refuses to acknowledge defeat",
        "Turns compliments into insults",
        "Makes everything about Doom",
    ):
        assert habit in prompt, habit
    # The calibration: amused, never cruel, never about who the visitor is.
    assert "never cruel" in prompt
    assert "never on the visitor's looks, name, accent or identity" in prompt
    assert "entertained, not hurt" in prompt


# ─── Brevity: this is a live demo ─────────────────────────────────────────────

_SENTENCE_WORDS = 18
_LINE_SENTENCES = 3


def _sentences(line: str) -> list[str]:
    return [s for s in re.split(r"(?<=[.!?])\s+", line.strip()) if s]


def _check_brief(line: str, where: str) -> None:
    sentences = _sentences(line)
    assert len(sentences) <= _LINE_SENTENCES, f"{where}: {len(sentences)} sentences: {line!r}"
    for sentence in sentences:
        words = len(sentence.split())
        assert words <= _SENTENCE_WORDS, f"{where}: {words} words in {sentence!r}"
    assert ";" not in line, f"{where}: a semicolon chain: {line!r}"


def test_every_written_line_is_brief() -> None:
    lines: dict[str, str] = {
        "greeting": GREETING,
        "switch": transition_line("Abhishek"),
        "unmask offer": unmask_offer_line(),
        "unmask": unmask_line(),
        "farewell": farewell_line("Abhishek"),
        "question": question_line(3, 5, "What is Doctor Doom's first name?"),
    }
    for verdict in ("right", "wrong", "partial"):
        for more in (True, False):
            lines[f"judge {verdict} {more}"] = judge_line(verdict, "The Mind Stone", more=more)
    for more in (True, False):
        lines[f"timeout {more}"] = timeout_line("The Mind Stone", more=more)
    for act in ("throne", "chronicle", "trial", "verdict"):
        lines[f"floor {act}"] = floor_line(act)
    for where, line in lines.items():
        _check_brief(line, where)


@pytest.mark.skipif(not (CONTENT_DIR / "titles.json").is_file(), reason="content not merged yet")
def test_every_content_line_is_brief() -> None:
    content = load_content(CONTENT_DIR)
    for band in content.titles.bands:
        _check_brief(verdict_line("Abhishek", band.crowning), f"verdict {band.score}")
    for chapter in content.chronicle.chapters:
        for n, line in enumerate(chapter.spoken):
            _check_brief(line, f"{chapter.id} line {n}")


def test_the_prompt_states_the_length_limits() -> None:
    prompt = system_instruction(FIXTURE.chronicle)
    assert "Every sentence about 15 words or fewer" in prompt
    assert "A Chronicle answer is two or three sentences, the hook included" in prompt
    assert "A Trial reaction is one or two sentences" in prompt
    assert "The switch to the Trial is two sentences at most" in prompt
    assert "No stacked clauses, no chains of semicolons" in prompt
    assert "three to five" not in prompt
