"""DoomBrain: An Audience with Doom.

A :class:`voqalize_demos.GeminiBrain`. A visitor puts on headphones and talks to
Doctor Doom for about six minutes, in five acts: the Summons (Doom greets the
visitor as "Petitioner" and asks nothing about them), the Chronicle (they steer his history by voice), the Trial (five
questions of adaptive difficulty), the Verdict (a title by score) and the Unmasking
(the session replayed, to show how it was made).

What carries it:

* **Doom always speaks, in one model request per turn.** The visuals are Stage
  cues (``frontend/src/stage/scene.json``): the model writes ``{chapter: mask}``
  or ``{focus: Forge}`` inside the words it speaks, and the page moves as the
  voice reaches them, so telling the Chronicle needs no tool at all and the
  answer is the reply. What changes the audience's state (the
  Trial, a verdict, the bargain, the Unmasking, the goodbye) is a typed tool,
  and every one of those takes ``say``: Doom's words for that moment, spoken by
  the brain as the turn's speech (cues in it fire too), with a written line of
  his when ``say`` is empty or too short. A turn that calls a tool and writes
  nothing therefore still speaks, and no second request is ever made for it.

* **Python owns the structure; the model owns the voice.** Which question comes
  next, the score, the strikes, the Doombot's step, the title, the time cap and
  when the Trial may begin are all decided here (``trial.py`` and the tools
  below). The model says whether an answer was right and speaks in character.

* **The fixed beats are written lines.** Each question is read out, and the verdict
  pronounced, by the brain with :meth:`say_line` after the model's own line, so the
  words match the screen exactly and the model never paraphrases a question or
  says an answer before judging it. A *beat* pairs the screen actions with the line,
  and both wait for the end of the model's response, so the next question does not
  replace the one being judged while Doom is still reacting to it. A beat is
  checked again when its turn comes (:meth:`DoomBrain._still_due`): a countdown
  or an answer may have overtaken it, and a stale beat is dropped, not spoken.

* **One question at a time, and its clock starts when it is heard.** The question
  goes up on screen, with its countdown, when the line reading it has played out
  (:meth:`DoomBrain.on_finalize`), and the brain's own clock starts at that same
  moment, so the two agree. A timeout, from the screen or from that clock, applies
  only to the open question whose countdown is running, once; a judged question
  is never judged again. When a timeout moves the Trial on, the model is told the
  next question's id and answer in a note, as a tool result would have.

* **The brain keeps a mirror of the screen** (``self.screen``), folded from the
  typed actions it dispatched and, for Stage moves (the model's cues and its own),
  from the page's results once a move is applied; a cue the page could not make
  is told to the model in one line, and nothing waits on it.

* **Time is Python's.** :meth:`_pace` runs before every model request: at the
  Chronicle's end the turn may only call ``begin_trial``, after the Trial's end no
  further question is asked, and at the cap the turn may only call ``dismiss``.
  The clock is injected, so the tests run six minutes in no time.
"""

from __future__ import annotations

import contextlib
import random
import re
import time
from collections.abc import AsyncGenerator, Callable
from contextvars import ContextVar
from dataclasses import dataclass, field
from typing import Any, Literal

from google import genai
from loguru import logger
from pydantic import BaseModel, Field
from voqalize_demos import DEFAULT_MODEL, PATIENCE, GeminiBrain

from voqalize.sdk import (
    Action,
    AppEvent,
    AppEvents,
    Finalize,
    RTVIMessage,
    Session,
    Speech,
    SpeechChunk,
    UserIdle,
    UserMessage,
)
from voqalize.sdk.stage import Mirror, Stage, StageCue, StageMove, StagePageEvents, StageResult
from voqalize.sdk.voice import ToolChoice
from voqalize.sdk.wire import (
    AckConfig,
    Config,
    IdleConfig,
    Language,
    LateConfig,
    SttConfig,
    TtsConfig,
)

from .content import TRIAL_LENGTH, Content, Question, load_content
from .prompts import (
    GREETING,
    crowd_text,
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
from .stage_gen import SPEC
from .trial import MAX_STRIKES, Trial

#: The avatar character the page shows, and the voice that speaks for it. The page
#: names the character in the connect request's init (``{"avatar": "vincent"}``);
#: anything else, or nothing, is Emily.
VOICES: dict[str, str] = {
    "emily": "aurivox-1/emily",
    "vincent": "aurivox-1/vincent",
}
DEFAULT_AVATAR = "emily"
#: The default voice.
VOICE = VOICES[DEFAULT_AVATAR]


def voice_for(init: object) -> str:
    """The voice for the character the page chose, from the allowlist only."""
    avatar = init.get("avatar") if isinstance(init, dict) else None  # pyright: ignore[reportUnknownMemberType, reportUnknownVariableType]
    return VOICES.get(str(avatar).strip().lower(), VOICE) if avatar else VOICE


#: Seconds on each question's countdown.
QUESTION_SECONDS = 30
#: How long past a countdown the brain waits for the screen's timeout event before
#: deciding the timeout from its own clock.
TIMEOUT_GRACE_S = 2.0
#: The silence after Doom stops speaking before Voqalize hands him the floor. Doom
#: says nothing on it unless a countdown has run out or the time is up.
IDLE_MS = 3000

#: The audience's clock, in seconds from the session's start.
CHRONICLE_NUDGE_S = 100.0  # a note: move to the Trial after this chapter
CHRONICLE_END_S = 150.0  # the Trial begins on the next turn, whatever was asked
TRIAL_END_S = 300.0  # the answer being judged is the last one
CAP_S = 360.0  # the next turn says goodbye and dismisses

#: Words that are not an answer: an `answer` made only of these is no answer.
UNCOMMITTED = re.compile(
    r"\b(?:u+m+|u+h+|h+m+|e+r+m*|a+h+|wait|hold on|let me think|thinking|"
    r"one (?:sec|second|moment)|hang on|repeat|again|sorry|what)\b|[^\w\s]",
    re.IGNORECASE,
)

#: How Doom addresses every visitor: he never asks their name.
DEFAULT_ADDRESS = "Petitioner"


# ─── Brain -> screen: the typed actions (wire names pinned to window.doom) ──────

Scene = Literal["summons", "throne", "chronicle", "trial", "verdict", "unmask"]
Shot = Literal["wide", "close", "table", "orbit"]
Tone = Literal["calm", "amused", "wrath", "respect"]
MapView = Literal["latveria", "off"]
AnswerVerdict = Literal["right", "wrong", "partial", "timeout"]


class EnterScene(Action, name="enter_scene"):
    """A cinematic transition to one of the six scenes."""

    scene: Scene


class SetAddress(Action, name="set_address"):
    """The plate reading how Doom will address the visitor; also used on the
    crest and the leaderboard."""

    address_as: str


class AskQuestion(Action, name="ask_question"):
    """A Trial question: the rune gauge counts ``seconds`` down."""

    question_id: str
    text: str
    seconds: int
    number: int
    total: int


class JudgeAnswer(Action, name="judge_answer"):
    """The verdict on one question. ``doombot_step`` is the strike count (0 to 3);
    ``correct_answer`` is null when the visitor was right."""

    question_id: str
    verdict: AnswerVerdict
    doombot_step: int = Field(ge=0, le=MAX_STRIKES)
    correct_answer: str | None


class OfferBargain(Action, name="offer_bargain"):
    """The contract scroll: Doom's price for a hint. Reveal ``hint`` only once
    the bargain is accepted."""

    price: str
    hint: str


class CloseBargain(Action, name="close_bargain"):
    """The scroll is settled: accepted (show the hint) or declined (roll it up).
    Sent for a voice answer, a tap (echoed, so the page has one source of truth)
    and a question judged while the scroll was still open (declined)."""

    accepted: bool


class Crown(Action, name="crown"):
    """The Verdict: the forged crest with the address, title and score."""

    title: str
    address_as: str
    score: int
    total: int


class CrowdAnnounce(Action, name="crowd_announce"):
    """A line for the crowd window only."""

    text: str
    address_as: str | None


class Unmask(Action, name="unmask"):
    """The room peels away and the page replays this session from its own log."""


class Dismiss(Action, name="dismiss"):
    """The session is over: back to the storm and the attract loop."""


class Suggest(Action, name="suggest"):
    """Up to three short phrases the visitor can say next, shown as on-screen
    hints. Each is something the current act's tools handle; an empty list hides
    the hints."""

    phrases: list[str] = Field(max_length=3)


ScreenAction = (
    EnterScene
    | SetAddress
    | AskQuestion
    | JudgeAnswer
    | OfferBargain
    | CloseBargain
    | Crown
    | CrowdAnnounce
    | Unmask
    | Dismiss
    | Suggest
)


# ─── What the visitor may say: the hints, each tied to what handles it ────────
# A hint is handled by a tool of the act, or by Doom telling the Chronicle with a
# Stage cue (the move's id), or, for the Trial, by begin_trial once the visitor
# says they are ready, which the hint itself does.

#: The phrase that opens each chapter, and the cue that shows it.
CHAPTER_HINTS: dict[str, tuple[str, str]] = {
    "origin": ("Tell me of your birth", "doom.chapter"),
    "scar": ("How were you scarred?", "doom.chapter"),
    "mask": ("Tell me about the mask", "doom.chapter"),
    "latveria": ("Tell me of Latveria", "doom.chapter"),
    "rival": ("Who is Reed Richards?", "doom.chapter"),
    "multiverse": ("Tell me of the multiverse", "doom.chapter"),
}
#: The phrase for each chapter's two threads (the ``focus`` cue). Ids are the screen's.
PART_HINTS: dict[tuple[str, str], str] = {
    ("origin", "village"): "Tell me of your people",
    ("origin", "mountains"): "What happened in the mountains?",
    ("scar", "machine"): "What was the machine for?",
    ("scar", "flare"): "Why did it explode?",
    ("mask", "mask"): "Why wear the iron mask?",
    ("mask", "forge"): "Who forged your armor?",
    ("latveria", "castle"): "How did you take the throne?",
    ("latveria", "gate"): "What became of the capital?",
    ("rival", "doom"): "Why do you hate Richards?",
    ("rival", "rival"): "Who is Valeria?",
    ("multiverse", "ring"): "What is Battleworld?",
    ("multiverse", "worlds"): "How did Battleworld end?",
}
TRIAL_HINT = ("Test me, Doom", "begin_trial")
UNMASK_HINT = ("Show me behind the mask", "unmask")
FAREWELL_HINT = ("Farewell, Doom", "dismiss")
#: Chapters told before the hints offer the Trial.
CHAPTERS_BEFORE_TRIAL_HINT = 2
#: Chapters told after which Doom may begin the Trial on his own.
CHAPTERS_BEFORE_TRIAL = 3
#: Words that say the visitor is ready for the Trial. A question about it ("How
#: would you start?") is not readiness, so the bare verbs are not here.
READY = re.compile(
    r"\b(test me|quiz me|judge me|challenge me|ask me|i'?m ready|i am ready|ready|"
    r"(begin|start) the (trial|test|quiz)|let'?s (begin|start|go|do it)|bring it on|"
    r"enough (history|stories|of this)|that'?s (all|enough)|i'?m done|move on|"
    r"(let'?s |can we |we can )?(proceed|continue|go ahead|move (on|forward)|skip( ahead)?)|"
    r"next( part| step)?)\b",
    re.IGNORECASE,
)
#: A plain yes, which says the visitor is ready only when Doom has just asked them so.
AFFIRM = re.compile(
    r"\b(yes|yeah|yep|sure|okay|ok|of course|absolutely|indeed|do it|go)\b", re.IGNORECASE
)
#: A ``say`` shorter than this many words is replaced by Doom's written line.
MIN_SAY_WORDS = 3


# ─── Screen -> brain: the four app events ─────────────────────────────────────


class QuestionTimedOut(AppEvent, name="question_timed_out"):
    """The countdown ran out on screen with no answer."""

    question_id: str


class BargainAnswered(AppEvent, name="bargain_answered"):
    """The visitor tapped accept or decline on the scroll."""

    accepted: bool


class MicMuted(AppEvent, name="mic_muted"):
    """The visitor muted or unmuted their microphone."""

    muted: bool


class HostReset(AppEvent, name="host_reset"):
    """The host ended the session (long-press on the sigil, or the key)."""


DoomEvent = QuestionTimedOut | BargainAnswered | MicMuted | HostReset
DOOM_EVENTS = AppEvents(QuestionTimedOut, BargainAnswered, MicMuted, HostReset)


# ─── Tool parameters ───────────────────────────────────────────────────────────
# A bare Literal fails google-genai's argument check, so each closed vocabulary
# travels inside a model, where it is validated. Field descriptions do not reach
# the model (google-genai drops them from the declaration): each tool's docstring
# and the prompt say what goes in ``say``. ``say`` defaults to empty so a call
# without it still runs; an empty one is spoken as Doom's written line.


class SayArgs(BaseModel):
    say: str = Field(default="", description="Doom's words for this moment.")


#: A call with no arguments at all still runs, and speaks Doom's written line.
_NO_SAY = SayArgs()


class JudgeArgs(BaseModel):
    say: str = Field(default="", description="Doom's reaction, spoken before the next question.")
    question_id: str = Field(description="The id of the question on screen.")
    answer: str = Field(
        description=(
            "The one answer the visitor committed to, in their words (e.g. 'Wakanda', "
            "'I don't know'). Only call judge_answer when there is exactly one."
        )
    )
    verdict: Literal["right", "partial", "wrong"] = Field(
        description="right, partial (close but incomplete) or wrong (including 'I don't know')."
    )


class BargainArgs(BaseModel):
    say: str = Field(default="", description="Doom's offer, spoken.")
    price: str = Field(description="Doom's playful price, one short sentence. Costs nothing real.")
    hint: str = Field(description="A hint toward the answer that does not contain it.")


class BargainAnswerArgs(BaseModel):
    say: str = Field(default="", description="Doom's words; the hint, if accepted.")
    accepted: bool = Field(description="True if they accepted Doom's terms.")


# ─── Beats: screen actions with a written line, after the model's own ────────


BeatKind = Literal["line", "question", "answer", "verdict"]


@dataclass
class Beat:
    """Screen actions and the line the brain speaks with them, played after the
    model's response. ``idle_only`` beats are dropped when the visitor speaks
    first (the timeout line: the model reacts to the timeout itself then).

    ``kind`` and ``question_id`` say what the beat is about, so it is checked
    again when it is played (:meth:`DoomBrain._still_due`): a ``question`` reads
    ``question_id`` aloud (the screen shows it when the reading has played out),
    an ``answer`` says the answer to a question whose countdown ran out, a
    ``verdict`` pronounces the verdict."""

    actions: tuple[ScreenAction, ...] = ()
    line: str | None = None
    idle_only: bool = False
    kind: BeatKind = "line"
    question_id: str | None = None


#: The beats of the turn under way. Per turn, not per brain: turns can overlap.
_BEATS: ContextVar[list[Beat] | None] = ContextVar("doom_beats", default=None)
#: What the tools of the turn under way gave Doom to say, in call order: the
#: model's ``say`` (empty when it gave none fit to speak) and Doom's written line.
_SAYS: ContextVar[list[tuple[str, str]] | None] = ContextVar("doom_says", default=None)


@dataclass
class _Bargain:
    question_id: str
    hint: str


@dataclass
class _Mirror:
    """What the brain last put on screen. Read by the tools, never by the model."""

    scene: Scene | None = None
    chapter: str | None = None
    focus: str | None = None
    map: MapView = "off"
    question: str | None = None
    doombot_step: int = 0
    address_as: str | None = None
    crowned: bool = False
    #: The chapters the hologram has shown, in order.
    chapters: list[str] = field(default_factory=list[str])
    dispatched: list[Action] = field(default_factory=list[Action])


Act = Literal["summons", "throne", "chronicle", "trial", "verdict", "unmask", "dismissed"]


def _norm(text: str) -> str:
    return re.sub(r"[^a-z0-9]+", " ", text.lower()).strip()


def _words(text: str) -> int:
    return len(re.sub(r"\{[^}]*\}", " ", text).split())


class DoomBrain(GeminiBrain):
    """One per session: Doom's prompt and tools, and this visitor's audience."""

    def __init__(
        self,
        *,
        client: genai.Client,
        content: Content | None = None,
        model: str = DEFAULT_MODEL,
        clock: Callable[[], float] = time.monotonic,
        rng: random.Random | None = None,
    ) -> None:
        self.content = content if content is not None else load_content()
        super().__init__(
            client=client,
            system_instruction=system_instruction(
                self.content.chronicle, PART_HINTS, SPEC.prompt_lines()
            ),
            model=model,
        )
        self._clock = clock
        self._rng = rng if rng is not None else random.Random()
        self._started_at: float | None = None
        #: The visuals: cues the model writes, and the moves the brain makes itself.
        self.stage = Stage(
            dispatch=self._stage_dispatch,
            moves=SPEC.move_set(),
            mirror=Mirror(SPEC),
            clock=clock,
        )

        self.act: Act = "summons"
        self.screen = _Mirror()
        self.mood: Tone = "calm"
        self.trial: Trial | None = None
        self.title: str | None = None
        self.mic_muted = False
        #: What the visitor said last: the Trial begins only when they are ready.
        self._heard = ""
        #: Doom's last reply asked whether the visitor is ready for the Trial, so a
        #: plain yes now means they are.
        self._offered_trial = False
        #: Stage moves sent and not yet answered: (move, its value, a model's cue).
        self._pending: dict[str, tuple[str, str, bool]] = {}
        self._bargain: _Bargain | None = None
        self._bargain_used = False
        #: The question being read aloud, and the exact line, until it has played out.
        self._reading: tuple[str, str] | None = None
        #: The question on screen with its countdown running, and when the brain's
        #: own clock calls it (the countdown plus a grace for the screen's event).
        self._armed: str | None = None
        self._deadline: float | None = None
        #: The questions read aloud, in order.
        self._read: list[str] = []
        self._verdict_spoken = False
        #: The hints on screen, each with the tool that handles it.
        self.hints: list[tuple[str, str]] = []
        self._hints_shown = False
        #: Beats made outside a turn (a timeout from the screen), spoken at the next one.
        self._held: list[Beat] = []
        #: The one tool a paced turn may call, so the tool list includes it.
        self._forced: str | None = None
        self._nudged = False

    # ─── The clock ──────────────────────────────────────────────────────

    def elapsed(self) -> float:
        """Seconds since the session started."""
        return 0.0 if self._started_at is None else self._clock() - self._started_at

    # ─── Tools, by act ──────────────────────────────────────────────────

    @property
    def tools(self) -> list[Callable[..., Any]]:
        """The state tools of the act. The Chronicle needs none to be told: Doom
        tells it in his reply, with cues for the hologram."""
        by_act: dict[Act, list[Callable[..., Any]]] = {
            "summons": [self.dismiss],
            "throne": [self.dismiss],
            "chronicle": [
                *([self.begin_trial] if self.trial_may_begin() else []),
                self.dismiss,
            ],
            "trial": [
                self.judge_answer,
                *([] if self._bargain_used else [self.offer_bargain]),
                *([self.answer_bargain] if self._bargain else []),
                self.dismiss,
            ],
            "verdict": [self.unmask, self.dismiss],
            "unmask": [self.dismiss],
            "dismissed": [],
        }
        tools = by_act[self.act]
        if self._forced is not None:
            forced = getattr(self, self._forced)
            if forced not in tools:
                tools = [*tools, forced]
        return tools

    def trial_may_begin(self) -> bool:
        """The Trial begins when the visitor says they are ready, once they have
        heard enough of the Chronicle, or when time runs short (:meth:`_pace`)."""
        if self.act not in ("summons", "throne", "chronicle"):
            return False
        return (
            bool(READY.search(self._heard))
            or (self._offered_trial and bool(AFFIRM.search(self._heard)))
            or len(self.screen.chapters) >= CHAPTERS_BEFORE_TRIAL
            or self.elapsed() >= CHRONICLE_END_S
        )

    def handles(self, handler: str) -> bool:
        """Whether a hint's handler works now: a tool of this act, a Stage move,
        or the Trial, which the hint's own words ask for."""
        names = {t.__name__ for t in self.tools}
        return handler in names or handler in self.stage.moves or handler == "begin_trial"

    # ─── Callbacks ──────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        """The chosen character's voice in English on both legs, before the first
        word. Ack is off: a "Sure." in front of Doom's reply is not something Doom
        would say."""
        voice = voice_for(session.init)
        await session.configure(
            Config(
                stt=SttConfig(language=Language.EN, patience=PATIENCE),
                tts=TtsConfig(voice=voice, language=Language.EN),
                idle=IdleConfig(timeout_ms=IDLE_MS),
                ack=AckConfig(enabled=False),
            )
        )
        if session.can_late:
            with contextlib.suppress(Exception):
                await session.configure(Config(late=LateConfig(text="Doom is considering.")))
        self._started_at = self._clock()
        self._show(EnterScene(scene="summons"))
        self._move("doom.camera", shot="wide")
        self._set_mood("calm")
        logger.info("doom: session start, voice {}", voice)

    async def greet(self, session: Session) -> str:
        """The Summons, written: Doom greets the petitioner and opens the Chronicle.
        He asks nothing about them; every visitor is addressed as Petitioner."""
        self._set_address(DEFAULT_ADDRESS)
        self.act = "chronicle"
        self._show(EnterScene(scene="chronicle"))
        self._move("doom.camera", shot="table")
        self._set_mood("amused")
        self._suggest_chronicle()
        return GREETING

    async def on_user_message(
        self, session: Session, msg: UserMessage
    ) -> AsyncGenerator[Speech, None]:
        if self.act == "dismissed":
            return  # the audience is over; whatever is said now is not to Doom
        self._heard = msg.text
        self.stage.visitor_spoke()
        async for event in super().on_user_message(session, msg):
            yield event

    async def respond(self, session: Session) -> AsyncGenerator[Speech, None]:
        """One model request, and everything the turn says, in order: the model's
        own words, then the ``say`` of each tool it called (or Doom's written
        line for it), then the beats its tools queued (the next question, the
        verdict). Cues anywhere in it go to the page as their words are spoken."""
        # Held beats first: they were made before anything this turn queues.
        beats: list[Beat] = [b for b in self._take_held() if not b.idle_only]
        says: list[tuple[str, str]] = []
        token = _BEATS.set(beats)
        said = _SAYS.set(says)
        try:
            choice = self._pace()
            turn = (
                super().respond(session)
                if choice is None
                else self.respond_with(session, tools=choice)
            )
            async for event in self.stage.cued(self._spoken(turn, says, beats)):
                yield event
        finally:
            self._forced = None
            self._flush(beats)
            self.stage.end_turn()
            if self.act == "chronicle":
                self._suggest_chronicle()
            with contextlib.suppress(ValueError):
                _BEATS.reset(token)
            with contextlib.suppress(ValueError):
                _SAYS.reset(said)

    async def _spoken(
        self,
        turn: AsyncGenerator[Speech, None],
        says: list[tuple[str, str]],
        beats: list[Beat],
    ) -> AsyncGenerator[Speech, None]:
        """The model's words, then each tool's ``say`` not already among them, then
        the beats. A call whose ``say`` was empty or too short is spoken as Doom's
        written line, unless the model spoke words of its own this turn. A turn
        that came to nothing at all still says Doom's line."""
        text: list[str] = []
        try:
            async for event in turn:
                if isinstance(event, SpeechChunk):
                    text.append(event.text)
                yield event
        finally:
            await turn.aclose()
        heard = _norm("".join(text))
        spoke = bool(heard)
        self._offered_trial = self.act == "chronicle" and "trial" in heard and "?" in "".join(text)
        for said, written in says:
            if said and heard and _norm(said) in heard:
                continue  # the model said it as text as well
            if not said and heard:
                continue  # no say, but the model spoke: its words stand
            say = said or written
            if not said:
                logger.info("doom: a call without words; Doom says {!r}", say)
            spoke = True
            async for event in self.say_line(say):
                yield event
        if not spoke and not any(b.line for b in beats) and self.act != "dismissed":
            line = floor_line(self.act)
            logger.warning("doom: the turn said nothing; Doom says {!r}", line)
            async for event in self.say_line(line):
                yield event
        async for event in self._play(beats):
            yield event

    async def on_user_idle(self, session: Session, idle: UserIdle) -> AsyncGenerator[Speech, None]:
        """Silence, unless a countdown has run out or Doom's time is spent. The
        visitor thinking through a question is not prompted."""
        beats: list[Beat] = []
        token = _BEATS.set(beats)
        try:
            if self.act == "dismissed":
                return
            if self.elapsed() >= CAP_S:
                lines: list[str] = []
                if self._verdict_due():
                    lines.append(self._conclude(spoken=False))
                    self._verdict_spoken = True
                self._take_held()  # a pending question or timeout line is moot now
                lines.append(farewell_line(self.screen.address_as or DEFAULT_ADDRESS))
                async for event in self.say_line(" ".join(lines), remember=True):
                    yield event
                self._dismiss()
                return
            # Held beats first (made earlier, outside a turn), then what the clock
            # decides now, so nothing is said out of order.
            beats.extend(self._take_held())
            self._check_countdown()
            async for event in self._play(beats):
                yield event
        finally:
            self._flush(beats)
            with contextlib.suppress(ValueError):
                _BEATS.reset(token)

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        """What the screen tells Doom: a Stage result for a cue, or one of its four
        events. None of them speaks."""
        staged = StagePageEvents.parse(msg)
        if staged is not None:
            folded = self.stage.handle(staged)  # pyright: ignore[reportCallIssue, reportArgumentType]
            if isinstance(folded, StageResult) and (note := self._applied(folded)):
                self.append_note(note)
            return
        event = DOOM_EVENTS.parse(msg)
        if event is None:
            return
        logger.info("doom: event {}", event)
        match event:
            case QuestionTimedOut():
                self._time_out(event.question_id)
            case BargainAnswered():
                if self._settle_bargain(event.accepted):
                    self.append_note(
                        "(The visitor tapped accept on Doom's scroll; the hint is on screen. "
                        "Give it aloud in your next line, never the answer.)"
                        if event.accepted
                        else "(The visitor tapped decline on Doom's scroll.)"
                    )
            case MicMuted():
                self.mic_muted = event.muted
                self.append_note(
                    "(The visitor muted their microphone.)"
                    if event.muted
                    else "(The visitor unmuted their microphone.)"
                )
            case HostReset():
                if self.act != "dismissed":
                    self._dismiss()
                session.end(reason="host reset")

    async def on_finalize(self, session: Session, fin: Finalize) -> None:
        """A unit played out. When it is the question being read, the visitor has
        now heard it: the question goes up on screen and its countdown starts, on
        the screen and on the brain's clock at the same moment."""
        await super().on_finalize(session, fin)
        reading = self._reading
        if reading is not None and fin.generated.strip() == reading[1].strip():
            self._reading = None
            self._arm(reading[0])

    # ─── The Summons ────────────────────────────────────────────────────

    def _say(self, said: str, written: str) -> None:
        """What this tool call says: the model's ``say``, or, when it is empty or
        too short to be an answer, Doom's written line for it."""
        says = _SAYS.get()
        fit = said.strip() if _words(said) >= MIN_SAY_WORDS else ""
        if said.strip() and not fit:
            logger.info("doom: say {!r} too short for Doom", said)
        if says is None:
            logger.warning("doom: a say outside a turn is not spoken: {!r}", fit or written)
            return
        says.append((fit, written))

    # ─── The Trial ──────────────────────────────────────────────────────

    async def begin_trial(self, args: SayArgs = _NO_SAY) -> str:
        """End the Chronicle and begin the Trial, only when the visitor says they
        are ready. `say`: Doom's words, spoken for you: one or two sardonic
        sentences turning the audience around (the visitor has asked enough;
        now Doom asks). The first question is read out for you after them; never
        read it yourself."""
        if self.act not in ("summons", "throne", "chronicle"):
            return "The Trial has already begun."
        if self.screen.address_as is None:
            self._set_address(DEFAULT_ADDRESS)
        address = self.screen.address_as or DEFAULT_ADDRESS
        self._say(args.say, transition_line(address))
        self._open_trial()
        assert self.trial is not None
        question = self._queue_next_question()
        if question is None:
            return "No question could be asked."
        return self._brief(question)

    async def judge_answer(self, args: JudgeArgs) -> str:
        """Judge the visitor's answer to the question on screen, once they have
        committed to one: said it plainly, or confirmed it when Doom asked. Never
        for thinking aloud, explaining, talk to someone else, a request to repeat,
        cut-off or garbled words, or two answers at once: then reply without this
        tool. `answer`: the one answer they gave. `say`: Doom's reaction, spoken
        for you before the next question: on right, grudging but warm praise; on
        wrong, partial or "I don't know", the correct answer and a spur onward (one
        or two short sentences). The next question, or the verdict, follows by
        itself."""
        trial = self.trial
        if self.act != "trial" or trial is None or trial.open is None:
            return "No question is waiting for a verdict."
        if args.question_id != trial.open.id:
            if trial.was_judged(args.question_id):
                return (
                    f"{args.question_id} is already judged and stands. The question on "
                    f"screen is {trial.open.id}; judge the visitor's answer to that one."
                )
            return f"The question on screen is {trial.open.id}; judge that one."
        if self._armed != trial.open.id and not self._is_reading(trial.open.id):
            return (
                f"{trial.open.id} has not been read out yet; it is read after your words. "
                "Judge it only when the visitor answers it."
            )
        if not UNCOMMITTED.sub("", args.answer).strip():
            return (
                "No answer was committed, so nothing is judged. Ask in one short line "
                "for their answer; judge when they give one."
            )
        question = trial.open
        logger.info("doom: judged {} {} on answer {!r}", question.id, args.verdict, args.answer)
        more = trial.strikes + (args.verdict == "wrong") < MAX_STRIKES and (
            len(trial.verdicts) + 1 < trial.length
        )
        self._say(args.say, judge_line(args.verdict, question.answer, more=more))
        return self._judge(args.verdict)

    async def offer_bargain(self, args: BargainArgs) -> str:
        """Once per audience: offer a hint on the question on screen, at a playful
        price. The hint must not contain the answer. `say`: Doom's offer, spoken
        for you; then wait for the visitor to accept or decline."""
        trial = self.trial
        if trial is None or trial.open is None:
            return "No question is open to bargain over."
        if self._bargain_used:
            return "Doom bargains once. The offer is spent."
        if self._gives_away(trial.open, args.hint):
            return "That hint gives the answer away. Offer one that points toward it without saying it."
        self._say(args.say, f"Doom offers you a bargain. {args.price[:160]} Do you accept?")
        self._bargain_used = True
        self._bargain = _Bargain(question_id=trial.open.id, hint=args.hint)
        self._show(OfferBargain(price=args.price[:160], hint=args.hint[:160]))
        self._set_mood("amused")
        return "The scroll is up. They will tap or say accept or decline."

    async def answer_bargain(self, args: BargainAnswerArgs) -> str:
        """The visitor accepted or declined the bargain out loud. `say`: Doom's
        words, spoken for you; if they accepted, the hint, never the answer."""
        hint = self._bargain.hint if self._bargain else None
        if not self._settle_bargain(args.accepted):
            return "No bargain is waiting."
        written = (
            f"A bargain struck. Hear Doom's hint: {hint}"
            if args.accepted
            else "As you wish. Face it alone, then."
        )
        self._say(args.say, written)
        return f"Accepted. The hint: {hint}" if args.accepted else "Declined."

    # ─── The Verdict, the Unmasking, the end ───────────────────────────

    async def unmask(self, args: SayArgs = _NO_SAY) -> str:
        """The visitor wants to see behind the mask: play the Unmasking. `say`:
        Doom's words as it begins, spoken for you (one or two sentences)."""
        if self.act != "verdict":
            return "The Unmasking comes after the verdict."
        self._say(args.say, unmask_line())
        self.act = "unmask"
        self._show(EnterScene(scene="unmask"))
        self._move("doom.camera", shot="wide")
        self._show(Unmask())
        self._set_mood("calm")
        self._suggest([FAREWELL_HINT])
        return (
            "The Unmasking plays: this conversation replayed with its actions and timings. "
            "After a line about how the audience was made, a farewell and dismiss."
        )

    async def dismiss(self, args: SayArgs = _NO_SAY) -> str:
        """End the audience. `say`: a farewell worthy of a monarch, spoken for you."""
        if self.act == "dismissed":
            return "Already dismissed."
        self._say(args.say, farewell_line(self.screen.address_as or DEFAULT_ADDRESS))
        self._dismiss()
        return "Dismissed."

    # ─── Screen writes ──────────────────────────────────────────────────

    def _show(self, action: Action) -> None:
        """Dispatch one action and fold it into the mirror."""
        self.session.dispatch(action)
        self._fold(action)

    def _stage_dispatch(self, action: Action) -> None:
        """Stage's way to the page: a cue the model wrote, or a move the brain
        made with :meth:`_move`. Folded into the mirror as it is sent."""
        self.session.dispatch(action)
        self._fold(action)

    def _fold(self, action: Action) -> None:
        mirror = self.screen
        mirror.dispatched.append(action)
        match action:
            case StageCue() | StageMove():
                # Folded when the page reports it applied (:meth:`_applied`).
                values = (
                    list(action.args)
                    if isinstance(action, StageCue)
                    else [str(v) for v in action.args.values()]
                )
                self._pending[action.call_ref] = (
                    action.move,
                    values[0] if values else "",
                    isinstance(action, StageCue),
                )
            case EnterScene():
                mirror.scene = action.scene
            case SetAddress():
                mirror.address_as = action.address_as
            case AskQuestion():
                mirror.question = action.question_id
            case JudgeAnswer():
                mirror.question = None
                mirror.doombot_step = action.doombot_step
            case Crown():
                mirror.crowned = True
            case _:
                pass

    def _applied(self, result: StageResult) -> str | None:
        """A Stage result: an applied move goes into the mirror (and the hints
        follow it); a cue of the model's the page could not make is one line for
        the model. Moves the brain made itself are not told."""
        pending = self._pending.pop(result.call_ref, None)
        if pending is None:
            return None
        move, value, cued = pending
        if result.outcome in ("applied", "partial"):
            self._fold_move(move, value)
            if self.act == "chronicle":
                self._suggest_chronicle()
            return None
        return self._missed(result) if cued else None

    def _fold_move(self, move: str, value: str) -> None:
        mirror = self.screen
        value = value.strip().lower()
        if move == "doom.chapter" and self.content.chronicle.chapter(value) is not None:
            mirror.chapter = value
            mirror.focus = None
            mirror.map = "off"
            if value not in mirror.chapters:
                mirror.chapters.append(value)
        elif move == "doom.focus":
            mirror.focus = None if value in ("", "none") else value
        elif move == "doom.map":
            mirror.map = "latveria" if value == "latveria" else "off"
        elif move == "doom.mood" and value in ("calm", "amused", "wrath", "respect"):
            self.mood = value  # type: ignore[assignment]
        elif move == "doom.refuse" and self.mood != "wrath":
            self._set_mood("wrath")  # shutters slam: the hall darkens with them

    def _move(self, move: str, **args: str) -> None:
        """A visual the brain makes itself (a scene's camera, Doom's mood), as a
        Stage move: sent at once, never queued behind the model's cues."""
        self.stage.send(move, args, queue=False)

    def _missed(self, result: StageResult) -> str | None:
        """A cue the page could not make, in one line for the model: it must not
        say the screen showed it."""
        if result.outcome in ("applied", "partial", "undone") or result.moved:
            return None
        if any(r.why == "interrupted" for r in result.refused):
            return None
        offers = "; ".join(
            f"{r.arg}: {r.why}" + (f" (options: {', '.join(r.options[:8])})" if r.options else "")
            for r in result.refused
        )
        return (
            f"(Your {result.move} cue did not show on screen ({result.detail or result.outcome}"
            + (f"; {offers}" if offers else "")
            + "). Do not say it did.)"
        )

    def _set_address(self, address: str) -> None:
        self._show(SetAddress(address_as=address))

    def _set_mood(self, tone: Tone) -> None:
        if tone != self.mood or not any(
            isinstance(a, StageMove) and a.move == "doom.mood" for a in self.screen.dispatched
        ):
            self._move("doom.mood", tone=tone)
        self.mood = tone

    def _suggest(self, hints: list[tuple[str, str]]) -> None:
        """Put up to three hints on screen, each a (phrase, tool) pair, unless the
        same ones are already there."""
        hints = hints[:3]
        if self._hints_shown and hints == self.hints:
            return
        self._hints_shown = True
        self.hints = hints
        self._show(Suggest(phrases=[phrase for phrase, _ in hints]))

    def _suggest_chronicle(self) -> None:
        """The Chronicle's hints follow the story: the threads of the chapter on
        screen that are not in focus, then a chapter not yet told, and, after a
        few chapters, the Trial. With no chapter up, the chapter starters."""
        hints: list[tuple[str, str]] = []
        chapter = self.content.chronicle.chapter(self.screen.chapter or "")
        if chapter is not None and self.screen.map == "off":
            for part in chapter.parts:
                hint = PART_HINTS.get((chapter.id, part.id))
                if hint and part.id != self.screen.focus:
                    hints.append((hint, "doom.focus"))
            hints = hints[:2]
        untold = [
            CHAPTER_HINTS[c.id]
            for c in self.content.chronicle.chapters
            if c.id not in self.screen.chapters and c.id in CHAPTER_HINTS
        ]
        if len(self.screen.chapters) >= CHAPTERS_BEFORE_TRIAL_HINT:
            hints = [*hints[:1], *untold[:1], TRIAL_HINT]
        else:
            hints = [*hints, *untold][:3]
        self._suggest(hints)

    def _dismiss(self) -> None:
        self._suggest([])
        self._show(Dismiss())
        self.act = "dismissed"

    # ─── Beats ──────────────────────────────────────────────────────────

    def _queue(self, beat: Beat) -> None:
        """Play ``beat`` after the model's response in this turn, or, outside a
        turn, at the next one."""
        beats = _BEATS.get()
        if beats is None:
            self._held.append(beat)
        else:
            beats.append(beat)

    def _take_held(self) -> list[Beat]:
        held, self._held = self._held, []
        return held

    def _still_due(self, beat: Beat) -> bool:
        """Whether ``beat`` still belongs in the audience now, at the moment it
        would be played: beats wait behind the model's words, and a countdown, an
        answer or the clock can overtake them. Nothing is said after the verdict
        but the offer that is part of it; a question is read only while it is the
        open one and not yet read; an answer only before the next question is read;
        the verdict once, and never while a question is open."""
        trial = self.trial
        if beat.kind == "verdict":
            return not self._verdict_spoken and (trial is None or trial.open is None)
        if self._verdict_spoken:
            return False
        if beat.kind == "question":
            return (
                self.act == "trial"
                and trial is not None
                and trial.open is not None
                and trial.open.id == beat.question_id
                and beat.question_id not in self._read
            )
        if beat.kind == "answer":
            return trial is not None and (not self._read or self._read[-1] == beat.question_id)
        return True

    async def _play(self, beats: list[Beat]) -> AsyncGenerator[Speech, None]:
        while beats:
            beat = beats.pop(0)
            if not self._still_due(beat):
                logger.info("doom: dropped a {} beat that is no longer due", beat.kind)
                continue
            for action in beat.actions:
                self._show(action)
            if beat.kind == "verdict":
                self._verdict_spoken = True
            if beat.kind == "question" and beat.question_id and beat.line:
                self._read.append(beat.question_id)
                self._reading = (beat.question_id, beat.line)
            if beat.line:
                async for event in self.say_line(beat.line, remember=True):
                    yield event

    def _flush(self, beats: list[Beat]) -> None:
        """A turn cut short (the visitor spoke) before it reached these beats: the
        ones still due are held for the next turn, after the model's reply to what
        the visitor said, so a question not yet heard is still read before it is
        judged and the verdict is still spoken. A timeout's answer line is let go:
        the model has the note and answers the visitor itself."""
        while beats:
            beat = beats.pop(0)
            if beat.idle_only or not self._still_due(beat):
                continue
            if beat.line:
                self._held.append(beat)
            else:
                for action in beat.actions:
                    self._show(action)

    # ─── Trial mechanics ────────────────────────────────────────────────

    def _open_trial(self) -> None:
        self.act = "trial"
        self.trial = Trial(bank=list(self.content.trivia.questions), rng=self._rng)
        if self.screen.map != "off":
            self._move("doom.map", view="off")
        self._show(EnterScene(scene="trial"))
        self._move("doom.camera", shot="close")
        self._set_mood("wrath")
        self._suggest([])  # no hints in the Trial: the answers are the visitor's

    def _queue_next_question(self) -> Question | None:
        trial = self.trial
        if trial is None:
            return None
        question = trial.next_question()
        if question is None:
            return None
        self._queue(
            Beat(
                line=question_line(trial.number, trial.length, question.text),
                kind="question",
                question_id=question.id,
            )
        )
        return question

    def _is_reading(self, question_id: str) -> bool:
        return self._reading is not None and self._reading[0] == question_id

    def _arm(self, question_id: str) -> None:
        """The visitor has heard ``question_id``: put it on screen with its
        countdown, and start the brain's own clock on it at the same moment. Only
        the open question, and only once."""
        trial = self.trial
        if trial is None or trial.open is None or trial.open.id != question_id:
            return
        if self._armed == question_id:
            return
        question = trial.open
        number = next(i for i, q in enumerate(trial.asked, 1) if q.id == question_id)
        self._show(
            AskQuestion(
                question_id=question.id,
                text=question.text,
                seconds=QUESTION_SECONDS,
                number=number,
                total=trial.length,
            )
        )
        self._armed = question_id
        self._deadline = self._clock() + QUESTION_SECONDS + TIMEOUT_GRACE_S

    def _brief(self, question: Question) -> str:
        """What the model needs to judge ``question``, and only it."""
        trial = self.trial
        assert trial is not None
        accept = "; ".join(question.accept) or "nothing else"
        return (
            f"Question {trial.number} of {trial.length} (id {question.id}) is read out for you "
            f'after your words, then shown on screen: "{question.text}" The answer: '
            f"{question.answer}. Also accept: {accept}. After judging you may use: "
            f"{question.explain} Never say or hint the answer before calling judge_answer."
        )

    def _judge(self, verdict: AnswerVerdict) -> str:
        trial = self.trial
        assert trial is not None
        assert trial.open is not None
        if self.elapsed() >= TRIAL_END_S:
            trial.close()
        if self._bargain is not None:
            self._settle_bargain(False)
        if self._armed != trial.open.id:
            self._arm(trial.open.id)  # answered while being read: show it before judging it
        self._armed = None
        self._deadline = None
        if self._is_reading(trial.open.id):
            self._reading = None
        judged = trial.judge(verdict)
        question = judged.question
        self._show(
            JudgeAnswer(
                question_id=question.id,
                verdict=verdict,
                doombot_step=judged.doombot_step,
                correct_answer=None if verdict == "right" else question.answer,
            )
        )
        if verdict == "right":
            self._set_mood("respect")
        elif verdict == "partial":
            self._set_mood("calm")
        else:
            self._set_mood("amused")
        status = f"Judged {verdict}: score {trial.score}, strikes {trial.strikes} of {MAX_STRIKES}."
        if judged.over:
            self._conclude()
            return (
                f"{status} The Trial is over. Doom's verdict ({self.title}) and the offer to "
                "unmask are spoken for you after your words; never pronounce or repeat them "
                "yourself. If they want to see behind the mask, call unmask; if not, a "
                "farewell and dismiss."
            )
        nxt = self._queue_next_question()
        if nxt is None:
            self._conclude()
            return (
                f"{status} No questions remain; the verdict is spoken for you. Never "
                "pronounce or repeat it yourself."
            )
        return f"{status} {self._brief(nxt)}"

    def _time_out(self, question_id: str) -> bool:
        """The countdown on ``question_id`` ran out: judge it a timeout and queue
        what follows. Only the open question, only once its countdown is running
        (it has been read and shown), and only once: a judged question is not open."""
        trial = self.trial
        if self.act != "trial" or trial is None or trial.open is None:
            return False
        if trial.open.id != question_id or self._armed != question_id:
            return False
        answer = trial.open.answer
        # Queued before the verdict on it, so its line is said first.
        beat = Beat(idle_only=True, kind="answer", question_id=question_id)
        self._queue(beat)
        result = self._judge("timeout")
        beat.line = timeout_line(answer, more=not trial.over)
        # The model hears what follows, the next question's id and answer included:
        # without them it cannot judge the next answer.
        self.append_note(
            f"(The countdown on {question_id} ran out with no answer. Doom judged it a "
            f"timeout; the answer was {answer}. Do not judge {question_id} again. {result})"
        )
        return True

    def _check_countdown(self) -> None:
        """The brain's own clock, behind the screen's timeout event: the open
        question's countdown, started when it was shown."""
        trial = self.trial
        if trial is None or trial.open is None or self._deadline is None:
            return
        if self._armed == trial.open.id and self._clock() >= self._deadline:
            self._time_out(trial.open.id)

    def _gives_away(self, question: Question, hint: str) -> bool:
        said = f" {_norm(hint)} "
        for answer in (question.answer, *question.accept):
            norm = _norm(answer)
            if len(norm) >= 3 and f" {norm} " in said:
                return True
        return False

    def _settle_bargain(self, accepted: bool) -> bool:
        if self._bargain is None:
            return False
        self._bargain = None
        self._show(CloseBargain(accepted=accepted))
        if accepted:
            self._set_mood("amused")
        return True

    def _verdict_due(self) -> bool:
        return self.act in ("summons", "throne", "chronicle", "trial") and not self.screen.crowned

    def _conclude(self, *, spoken: bool = True) -> str:
        """The Verdict: the crest, the crowd's line and the scene now; the spoken
        verdict and the offer to unmask as a beat (unless ``spoken`` is false, at the
        cap, where there is no time left to offer anything). Returns the verdict line."""
        trial = self.trial
        score = trial.score if trial is not None else 0
        band = self.content.titles.for_score(score)
        address = self.screen.address_as or DEFAULT_ADDRESS
        if self.screen.crowned:  # once only, whoever asks
            return verdict_line(address, band.crowning)
        if trial is not None:
            trial.close()
            if self._bargain is not None:
                self._settle_bargain(False)
        self._armed = None
        self._deadline = None
        self.title = band.title
        self.act = "verdict"
        self._show(EnterScene(scene="verdict"))
        self._move("doom.camera", shot="orbit")
        self._show(Crown(title=band.title, address_as=address, score=score, total=TRIAL_LENGTH))
        self._show(
            CrowdAnnounce(
                text=crowd_text(address, score, TRIAL_LENGTH, band.title), address_as=address
            )
        )
        self._set_mood("respect" if score >= 3 else "amused")
        self._suggest([UNMASK_HINT])
        line = verdict_line(address, band.crowning)
        if spoken:
            self._queue(Beat(line=f"{line} {unmask_offer_line()}", kind="verdict"))
        return line

    # ─── Pacing ─────────────────────────────────────────────────────────

    def _pace(self) -> ToolChoice | None:
        """Move the audience along on time. Returns the one tool this turn may
        call, when time forces one."""
        elapsed = self.elapsed()
        if self.act == "dismissed":
            return None
        if elapsed >= CAP_S:
            if self._verdict_due():
                self._conclude(spoken=False)
                self._verdict_spoken = True
            self.append_note(
                "(Doom's time is up. Call dismiss; in its say, one or two sentences: name "
                f"the visitor's title, {self.title}, then a farewell.)"
            )
            self._forced = "dismiss"
            return ToolChoice.only("dismiss")
        if self.act in ("summons", "throne", "chronicle") and elapsed >= CHRONICLE_END_S:
            self.append_note(
                "(Doom's time grows short. Call begin_trial now; in its say, turn the audience "
                "to the Trial in one or two sardonic sentences.)"
            )
            self._forced = "begin_trial"
            return ToolChoice.only("begin_trial")
        if self.act == "chronicle" and elapsed >= CHRONICLE_NUDGE_S and not self._nudged:
            self._nudged = True
            self.append_note(
                "(Doom's time grows short: end this answer by telling the visitor the Trial "
                "is near, and ask whether they are ready to be tested.)"
            )
        if self.act == "trial" and elapsed >= TRIAL_END_S and self.trial and not self.trial.closed:
            self.append_note("(Doom's time grows short: the answer you judge now is the last.)")
        return None
