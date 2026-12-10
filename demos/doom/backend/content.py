"""The curated content Doom speaks from, read and checked once per process.

Three files under ``content/`` (written by the content track, BUILD.md section 4):

* ``chronicle.json``: the six chapters of the Chronicle, each with the two parts the
  hologram can focus, the facts Doom may state (each with its source) and a few short
  lines in his voice, each grounded in one of those facts. The facts go into the
  system prompt: they are the only lore Doom may state.
* ``trivia.json``: the Trial's question bank. Never in the prompt; a question and its
  answer reach the model only through the tool that puts that question on screen.
* ``titles.json``: the verdict titles, one per score band.

The chapter ids and part ids are pinned here, because the screen already knows them
(``doom-lookdev/shared/timeline.js``) and a chapter the screen cannot draw is a turn
that shows nothing. A file that breaks the schema fails at load, before any session
opens, not mid-call.
"""

from __future__ import annotations

import json
from dataclasses import dataclass
from functools import cache
from pathlib import Path
from typing import Literal, get_args

from pydantic import BaseModel, Field, model_validator

#: Where the real content lives, beside this file.
CONTENT_DIR = Path(__file__).parent / "content"

ChapterId = Literal["origin", "scar", "mask", "latveria", "rival", "multiverse"]
Topic = Literal["avengers", "multiverse", "lore", "doom"]

#: The two parts of each chapter the hologram can focus, as the screen names them.
CHAPTER_PARTS: dict[str, tuple[str, str]] = {
    "origin": ("village", "mountains"),
    "scar": ("machine", "flare"),
    "mask": ("mask", "forge"),
    "latveria": ("castle", "gate"),
    "rival": ("doom", "rival"),
    "multiverse": ("ring", "worlds"),
}
assert set(CHAPTER_PARTS) == set(get_args(ChapterId)), "CHAPTER_PARTS and ChapterId disagree"

#: The highest score a Trial can reach, which is also its length.
TRIAL_LENGTH = 5


class Part(BaseModel):
    id: str
    label: str


class Fact(BaseModel):
    text: str = Field(min_length=1)
    source_url: str = Field(min_length=1)


class Chapter(BaseModel):
    id: ChapterId
    title: str
    line: str
    parts: list[Part]
    facts: list[Fact] = Field(min_length=1)
    spoken: list[str] = Field(min_length=1)

    @model_validator(mode="after")
    def _parts_match_the_screen(self) -> Chapter:
        got = tuple(p.id for p in self.parts)
        want = CHAPTER_PARTS[self.id]
        if sorted(got) != sorted(want):
            raise ValueError(f"chapter {self.id!r} has parts {got}, the screen draws {want}")
        return self


class Chronicle(BaseModel):
    chapters: list[Chapter]

    @model_validator(mode="after")
    def _all_six(self) -> Chronicle:
        ids = [c.id for c in self.chapters]
        if sorted(ids) != sorted(CHAPTER_PARTS):
            raise ValueError(f"chronicle chapters are {ids}, expected {list(CHAPTER_PARTS)}")
        return self

    def chapter(self, chapter_id: str) -> Chapter | None:
        return next((c for c in self.chapters if c.id == chapter_id), None)


class Question(BaseModel):
    id: str = Field(min_length=1)
    difficulty: int = Field(ge=1, le=3)
    topic: Topic
    text: str = Field(min_length=1)
    answer: str = Field(min_length=1)
    accept: list[str] = Field(default_factory=list)
    explain: str = ""
    source_url: str = Field(min_length=1)


class Trivia(BaseModel):
    questions: list[Question]

    @model_validator(mode="after")
    def _enough_for_a_trial(self) -> Trivia:
        ids = [q.id for q in self.questions]
        if len(set(ids)) != len(ids):
            raise ValueError("trivia question ids are not unique")
        if len(ids) < TRIAL_LENGTH:
            raise ValueError(f"a trial needs {TRIAL_LENGTH} questions, the bank has {len(ids)}")
        missing = {1, 2, 3} - {q.difficulty for q in self.questions}
        if missing:
            raise ValueError(f"no trivia question at difficulty {sorted(missing)}")
        return self


class TitleBand(BaseModel):
    """The verdict for one exact score: the title on the crest, and the line Doom
    says when he crowns it (it already carries the score, in words)."""

    score: int = Field(ge=0, le=TRIAL_LENGTH)
    title: str = Field(min_length=1)
    crowning: str = Field(min_length=1)


class Titles(BaseModel):
    total: int
    bands: list[TitleBand]

    @model_validator(mode="after")
    def _one_per_score(self) -> Titles:
        if self.total != TRIAL_LENGTH:
            raise ValueError(f"titles total is {self.total}, the Trial has {TRIAL_LENGTH}")
        scores = sorted(b.score for b in self.bands)
        if scores != list(range(TRIAL_LENGTH + 1)):
            raise ValueError(f"title bands cover scores {scores}, expected one each for 0..5")
        return self

    def for_score(self, score: int) -> TitleBand:
        return next(b for b in self.bands if b.score == score)


@dataclass(frozen=True)
class Content:
    chronicle: Chronicle
    trivia: Trivia
    titles: Titles


def _read(directory: Path, name: str) -> object:
    with (directory / name).open(encoding="utf-8") as f:
        return json.load(f)


@cache
def load_content(directory: Path = CONTENT_DIR) -> Content:
    """The three files, validated. Cached per directory: the files do not change
    while the process runs, and a session should not pay for reading them."""
    return Content(
        chronicle=Chronicle.model_validate(_read(directory, "chronicle.json")),
        trivia=Trivia.model_validate(_read(directory, "trivia.json")),
        titles=Titles.model_validate(_read(directory, "titles.json")),
    )
