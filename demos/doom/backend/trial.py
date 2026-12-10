"""The Trial, as plain Python: which question comes next, the score and the strikes.

No model decides any of this. The model hears the answer and says whether the
visitor got it (``right``, ``partial`` or ``wrong``); a countdown running out is
``timeout``, decided by the screen or the clock. Everything that follows from a
verdict is here:

* **Adaptive difficulty.** The first question is a warm-up at the easiest
  difficulty; after it, a right answer moves the next one up a step, a wrong one or a timeout down a step, and a
  partial one keeps it where it is. A question is never asked twice, and two in a
  row never share a topic when another question at that difficulty does not.
* **Score.** A right answer is one point. A partial answer earns no point and no
  strike: Doom concedes the visitor was close.
* **Strikes.** A wrong answer or a timeout is a strike, and each one moves the
  Doombot a step (``doombot_step`` is the strike count, 0 to 3). Three strikes end
  the Trial; so does the fifth question, or Doom's own clock (:meth:`Trial.close`).
"""

from __future__ import annotations

import random
from dataclasses import dataclass, field
from typing import Literal

from .content import TRIAL_LENGTH, Question

Verdict = Literal["right", "wrong", "partial", "timeout"]

#: How many strikes end the Trial; the Doombot's last step.
MAX_STRIKES = 3
#: The difficulty of the first question: a warm-up.
START_DIFFICULTY = 1


@dataclass(frozen=True)
class Judged:
    """What one verdict did."""

    question: Question
    verdict: Verdict
    doombot_step: int
    over: bool


@dataclass
class Trial:
    """One visitor's Trial. ``rng`` breaks ties, so a test can pin the order."""

    bank: list[Question]
    rng: random.Random = field(default_factory=random.Random)
    length: int = TRIAL_LENGTH
    difficulty: int = START_DIFFICULTY
    score: int = 0
    strikes: int = 0
    asked: list[Question] = field(default_factory=list[Question])
    verdicts: list[Verdict] = field(default_factory=list[Verdict])
    #: The question on screen, waiting for its verdict.
    open: Question | None = None
    closed: bool = False

    @property
    def over(self) -> bool:
        return self.closed or self.strikes >= MAX_STRIKES or len(self.verdicts) >= self.length

    @property
    def number(self) -> int:
        """The 1-based number of the question on screen (or the last one asked)."""
        return len(self.asked)

    def was_judged(self, question_id: str) -> bool:
        """Whether ``question_id`` was asked and already has its verdict."""
        return any(q.id == question_id for q in self.asked[: len(self.verdicts)])

    def next_question(self) -> Question | None:
        """Put the next question up and return it, or ``None`` when the Trial is over
        or the bank is empty. Only one question is open at a time."""
        if self.over or self.open is not None:
            return None
        used = {q.id for q in self.asked}
        candidates = [q for q in self.bank if q.id not in used]
        if not candidates:
            return None
        nearest = min(abs(q.difficulty - self.difficulty) for q in candidates)
        level = [q for q in candidates if abs(q.difficulty - self.difficulty) == nearest]
        last_topic = self.asked[-1].topic if self.asked else None
        fresh = [q for q in level if q.topic != last_topic] or level
        question = self.rng.choice(fresh)
        self.asked.append(question)
        self.open = question
        return question

    def judge(self, verdict: Verdict) -> Judged:
        """Settle the open question. Raises if none is open: a caller judges only
        the question it put up."""
        question = self.open
        if question is None:
            raise ValueError("no question is open")
        self.open = None
        self.verdicts.append(verdict)
        if verdict == "right":
            self.score += 1
            self.difficulty = min(3, self.difficulty + 1)
        elif verdict in ("wrong", "timeout"):
            self.strikes += 1
            self.difficulty = max(1, self.difficulty - 1)
        return Judged(
            question=question,
            verdict=verdict,
            doombot_step=min(self.strikes, MAX_STRIKES),
            over=self.over,
        )

    def close(self) -> None:
        """End the Trial early (Doom's clock): no further question is asked."""
        self.closed = True
