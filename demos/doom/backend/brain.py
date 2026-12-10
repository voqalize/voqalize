"""DoomBrain: An Audience with Doom.

A :class:`voqalize_demos.GeminiBrain`. A visitor puts on headphones and talks to
Doctor Doom for about six minutes, in five acts: the Summons (Doom asks how to
address them), the Chronicle (they steer his history by voice), the Trial (five
questions of adaptive difficulty), the Verdict (a title by score) and the Unmasking
(the session replayed, to show how it was made). Every act is a set of typed screen
actions; the page plays them.

What carries it:

* **Python owns the structure; the model owns the voice.** Which question comes
  next, the score, the strikes, the Doombot's step, the title, the time cap and the
  rival's refusal-then-grant are all decided here (``trial.py`` and the tools
  below). The model says whether an answer was right and speaks in character.

* **The fixed beats are written lines.** Each question is read out, and the verdict
  pronounced, by the brain with :meth:`say_line` after the model's own line, so the
  words match the screen exactly and the model never paraphrases a question or
  says an answer before judging it. A *beat* pairs the screen actions with the line,
  and both wait for the end of the model's response, so the next question does not
  replace the one being judged while Doom is still reacting to it.

* **The brain is the only writer of the screen,** apart from four app events, so it
  keeps its own mirror of what it dispatched (``self.screen``) and never reads a
  snapshot.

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
from voqalize_demos import DEFAULT_MODEL, PATIENCE, FallbackLine, GeminiBrain, landed

from voqalize.sdk import (
    Action,
    AppEvent,
    AppEvents,
    RTVIMessage,
    Session,
    Speech,
    UserIdle,
    UserMessage,
)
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

from .content import TRIAL_LENGTH, ChapterId, Content, Question, load_content
from .prompts import (
    GREETING,
    crowd_text,
    farewell_line,
    question_line,
    system_instruction,
    timeout_line,
    unmask_offer_line,
    verdict_line,
)
from .trial import MAX_STRIKES, Trial

#: Emily stands in for Doom until his own voice lands: swapping is this one id.
VOICE = "aurivox-1/emily"

#: Seconds on each question's countdown.
QUESTION_SECONDS = 20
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

#: The address Doom chooses for a visitor who never gave one.
DEFAULT_ADDRESS = "Challenger"


# ─── Brain -> screen: the typed actions (wire names pinned to window.doom) ──────

Scene = Literal["summons", "throne", "chronicle", "trial", "verdict", "unmask"]
Shot = Literal["wide", "close", "table", "orbit"]
MapView = Literal["latveria", "off"]
AnswerVerdict = Literal["right", "wrong", "partial", "timeout"]


class EnterScene(Action, name="enter_scene"):
    """A cinematic transition to one of the six scenes."""

    scene: Scene


class Camera(Action, name="camera"):
    """A camera move over ``seconds``."""

    shot: Shot
    seconds: float


class SetAddress(Action, name="set_address"):
    """The plate reading how Doom will address the visitor; also used on the
    crest and the leaderboard."""

    address_as: str


class ShowChapter(Action, name="show_chapter"):
    """One chapter of the Chronicle on the hologram."""

    chapter_id: ChapterId


class Focus(Action, name="focus"):
    """Focus one part of the chapter on the hologram; ``null`` releases it."""

    part_id: str | None


class ShowMap(Action, name="map"):
    """The map of Latveria, or off."""

    view: MapView


class Refuse(Action, name="refuse"):
    """Shutters and Denied: Doom refuses a request."""

    request: str
    reason: str


class Mood(Action, name="mood"):
    """Doom's mood, each 0 to 1."""

    anger: float = Field(ge=0, le=1)
    amusement: float = Field(ge=0, le=1)
    respect: float = Field(ge=0, le=1)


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


ScreenAction = (
    EnterScene
    | Camera
    | SetAddress
    | ShowChapter
    | Focus
    | ShowMap
    | Refuse
    | Mood
    | AskQuestion
    | JudgeAnswer
    | OfferBargain
    | CloseBargain
    | Crown
    | CrowdAnnounce
    | Unmask
    | Dismiss
)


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
# travels inside a model, where it is validated.


class AddressArgs(BaseModel):
    address_as: str = Field(
        description="Exactly how the visitor asked to be addressed, e.g. 'Ananya' or 'Captain'."
    )


class ChapterArgs(BaseModel):
    chapter_id: ChapterId = Field(description="The Chronicle chapter to show.")


class FocusArgs(BaseModel):
    part_id: str | None = Field(
        default=None,
        description="One of the two part ids of the chapter on screen, or null to release.",
    )


class MapArgs(BaseModel):
    view: MapView = Field(description="'latveria' to show the map, 'off' to put it away.")


class RefuseArgs(BaseModel):
    request: str = Field(description="What the visitor asked for, in a few words.")
    reason: str = Field(description="Doom's reason, one short sentence in his voice.")


class MoodArgs(BaseModel):
    anger: float = Field(ge=0, le=1, description="0 calm to 1 furious.")
    amusement: float = Field(ge=0, le=1, description="0 stone to 1 amused.")
    respect: float = Field(ge=0, le=1, description="0 contempt to 1 grudging respect.")


class JudgeArgs(BaseModel):
    question_id: str = Field(description="The id of the question on screen.")
    verdict: Literal["right", "partial", "wrong"] = Field(
        description="right, partial (close but incomplete) or wrong (including 'I don't know')."
    )


class BargainArgs(BaseModel):
    price: str = Field(description="Doom's playful price, one short sentence. Costs nothing real.")
    hint: str = Field(description="A hint toward the answer that does not contain it.")


class BargainAnswerArgs(BaseModel):
    accepted: bool = Field(description="True if they accepted Doom's terms.")


# ─── Beats: screen actions with a written line, after the model's own ────────


@dataclass
class Beat:
    """Screen actions and the line the brain speaks with them, played after the
    model's response. ``idle_only`` beats are dropped when the visitor speaks
    first (the timeout line: the model reacts to the timeout itself then)."""

    actions: tuple[ScreenAction, ...] = ()
    line: str | None = None
    idle_only: bool = False


#: The beats of the turn under way. Per turn, not per brain: turns can overlap.
_BEATS: ContextVar[list[Beat] | None] = ContextVar("doom_beats", default=None)


@dataclass
class _MoodState:
    anger: float = 0.2
    amusement: float = 0.0
    respect: float = 0.0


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
    dispatched: list[ScreenAction] = field(default_factory=list[ScreenAction])


Act = Literal["summons", "throne", "chronicle", "trial", "verdict", "unmask", "dismissed"]


def _norm(text: str) -> str:
    return re.sub(r"[^a-z0-9]+", " ", text.lower()).strip()


def _clamp(value: float) -> float:
    return round(min(1.0, max(0.0, value)), 2)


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
            system_instruction=system_instruction(self.content.chronicle),
            model=model,
        )
        self._clock = clock
        self._rng = rng if rng is not None else random.Random()
        self._fallback = FallbackLine()
        self._started_at: float | None = None

        self.act: Act = "summons"
        self.screen = _Mirror()
        self.mood = _MoodState()
        self.trial: Trial | None = None
        self.title: str | None = None
        self.mic_muted = False
        self._rival_asks = 0
        self._bargain: _Bargain | None = None
        self._bargain_used = False
        self._asked_at: float | None = None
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
        by_act: dict[Act, list[Callable[..., Any]]] = {
            "summons": [self.set_address, self.refuse, self.set_mood, self.dismiss],
            "throne": [self.set_address, self.refuse, self.set_mood, self.dismiss],
            "chronicle": [
                self.set_address,
                self.show_chapter,
                self.focus,
                self.show_map,
                self.show_rival,
                self.begin_trial,
                self.refuse,
                self.set_mood,
                self.dismiss,
            ],
            "trial": [
                self.judge_answer,
                *([] if self._bargain_used else [self.offer_bargain]),
                *([self.answer_bargain] if self._bargain else []),
                self.refuse,
                self.set_mood,
                self.dismiss,
            ],
            "verdict": [self.unmask, self.refuse, self.set_mood, self.dismiss],
            "unmask": [self.set_mood, self.dismiss],
            "dismissed": [],
        }
        tools = by_act[self.act]
        if self._forced is not None:
            forced = getattr(self, self._forced)
            if forced not in tools:
                tools = [*tools, forced]
        return tools

    # ─── Callbacks ──────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        """Emily's voice in English on both legs, before the first word. Ack is off:
        a "Sure." in front of Doom's reply is not something Doom would say."""
        await session.configure(
            Config(
                stt=SttConfig(language=Language.EN, patience=PATIENCE),
                tts=TtsConfig(voice=VOICE, language=Language.EN),
                idle=IdleConfig(timeout_ms=IDLE_MS),
                ack=AckConfig(enabled=False),
            )
        )
        if session.can_late:
            with contextlib.suppress(Exception):
                await session.configure(Config(late=LateConfig(text="Doom is considering.")))
        self._started_at = self._clock()
        self._show(EnterScene(scene="summons"))
        self._show(Camera(shot="wide", seconds=0.0))
        self._set_mood(anger=0.2, amusement=0.0, respect=0.0)
        logger.info("doom: session start")

    async def greet(self, session: Session) -> str:
        """The Summons' question, written: Doom turns to the visitor and asks it."""
        self.act = "throne"
        self._show(EnterScene(scene="throne"))
        self._show(Camera(shot="close", seconds=2.4))
        return GREETING

    async def on_user_message(
        self, session: Session, msg: UserMessage
    ) -> AsyncGenerator[Speech, None]:
        if self.act == "dismissed":
            return  # the audience is over; whatever is said now is not to Doom
        async for event in super().on_user_message(session, msg):
            yield event

    async def respond(self, session: Session) -> AsyncGenerator[Speech, None]:
        """Pace the turn, run the model, then play the beats its tools queued."""
        beats: list[Beat] = [b for b in self._take_held() if not b.idle_only]
        token = _BEATS.set(beats)
        try:
            choice = self._pace()
            turn = (
                super().respond(session)
                if choice is None
                else self.respond_with(session, tools=choice)
            )
            async for event in self._fallback.speak_if_silent(self, turn):
                yield event
            async for event in self._play(beats):
                yield event
        finally:
            self._forced = None
            self._flush(beats)
            with contextlib.suppress(ValueError):
                _BEATS.reset(token)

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
                self._take_held()  # a pending question or timeout line is moot now
                lines.append(farewell_line(self.screen.address_as or DEFAULT_ADDRESS))
                async for event in self.say_line(" ".join(lines), remember=True):
                    yield event
                self._show(Dismiss())
                self.act = "dismissed"
                return
            self._check_countdown()
            beats.extend(self._take_held())
            async for event in self._play(beats):
                yield event
        finally:
            self._flush(beats)
            with contextlib.suppress(ValueError):
                _BEATS.reset(token)

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        """One of the four things the screen tells Doom. None of them speaks."""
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
                    self._show(Dismiss())
                    self.act = "dismissed"
                session.end(reason="host reset")

    # ─── The Summons and the Chronicle ──────────────────────────────────

    async def set_address(self, args: AddressArgs) -> str:
        """Record how the visitor asked Doom to address them, show it, and open the
        Chronicle. Say their address back once, regally, and invite them to choose
        a chapter, in the same response."""
        address = " ".join(args.address_as.split())[:40]
        if not address:
            return "No address given. Ask again, or choose one for them."
        self._set_address(address)
        if self.act in ("summons", "throne"):
            self.act = "chronicle"
            self._show(EnterScene(scene="chronicle"))
            self._show(Camera(shot="table", seconds=2.0))
            self._nudge_mood(amusement=0.2)
        landed("So be it.")
        chapters = ", ".join(f"{c.id} ({c.title})" for c in self.content.chronicle.chapters)
        return f"Addressed as {address}. The Chronicle is open: {chapters}. Let them choose."

    async def show_chapter(self, args: ChapterArgs) -> str:
        """Show one chapter of the Chronicle. Speak one line from that chapter with
        the call."""
        chapter = self.content.chronicle.chapter(args.chapter_id)
        if chapter is None:
            return f"No chapter {args.chapter_id!r}."
        if self.screen.map != "off":
            self._show(ShowMap(view="off"))
        self._show(ShowChapter(chapter_id=args.chapter_id))
        landed("Observe.", "Behold.")
        return f"Showing {chapter.title}. Parts: {', '.join(p.id for p in chapter.parts)}."

    async def focus(self, args: FocusArgs) -> str:
        """Point the hologram at one of the two parts of the chapter on screen, or
        release it with no part."""
        chapter = self.content.chronicle.chapter(self.screen.chapter or "")
        if chapter is None:
            return "No chapter is on screen. Show one first."
        parts = [p.id for p in chapter.parts]
        if args.part_id is not None and args.part_id not in parts:
            return f"{args.part_id!r} is not a part of {chapter.id}; use one of {parts}."
        self._show(Focus(part_id=args.part_id))
        landed("Observe.")
        return "Focused." if args.part_id else "Released."

    async def show_map(self, args: MapArgs) -> str:
        """Show the map of Latveria, or put it away."""
        self._show(ShowMap(view=args.view))
        if args.view == "latveria":
            landed("Latveria.")
        return "The map is up." if args.view == "latveria" else "The map is away."

    async def show_rival(self) -> str:
        """The visitor asked to see Doom's rival by name (Reed Richards, Mister
        Fantastic). The first time Doom refuses on screen; asked again later, he
        grants a grudging view. Say which, in Doom's voice, with the call."""
        self._rival_asks += 1
        if self._rival_asks == 1:
            self._show(
                Refuse(
                    request="Show Reed Richards",
                    reason="Doom will not give that man the screen.",
                )
            )
            self._nudge_mood(anger=0.3)
            return (
                "Refused on screen. If they ask again later, call show_rival again: it "
                "will be granted, grudgingly."
            )
        if self.screen.map != "off":
            self._show(ShowMap(view="off"))
        if self.screen.chapter != "rival":
            self._show(ShowChapter(chapter_id="rival"))
        self._show(Focus(part_id="rival"))
        self._set_mood(anger=0.4, amusement=0.3, respect=self.mood.respect)
        return "Granted, grudgingly: the rival is in focus. Speak with ill grace; never praise him."

    async def refuse(self, args: RefuseArgs) -> str:
        """Refuse on screen: anything Doom will not show or say, such as the new
        film's plot. Say the reason in Doom's voice with the call."""
        self._show(Refuse(request=args.request[:80], reason=args.reason[:120]))
        self._nudge_mood(anger=0.2)
        return "Refused on screen."

    async def set_mood(self, args: MoodArgs) -> str:
        """Move Doom's mood on screen when the visitor's words move him."""
        self._set_mood(anger=args.anger, amusement=args.amusement, respect=args.respect)
        return "Mood set."

    # ─── The Trial ──────────────────────────────────────────────────────

    async def begin_trial(self) -> str:
        """End the Chronicle and begin the Trial. Say one line with the call; the
        first question is read out for you after it. Do not read it yourself."""
        if self.act not in ("summons", "throne", "chronicle"):
            return "The Trial has already begun."
        if self.screen.address_as is None:
            self._set_address(DEFAULT_ADDRESS)
        self._open_trial()
        assert self.trial is not None
        question = self._queue_next_question()
        if question is None:
            return "No question could be asked."
        return self._brief(question)

    async def judge_answer(self, args: JudgeArgs) -> str:
        """Judge the visitor's answer to the question on screen. In the same
        response react in one sentence; on wrong or partial say the correct answer.
        The next question, or the verdict, is spoken for you after your line."""
        trial = self.trial
        if self.act != "trial" or trial is None or trial.open is None:
            return "No question is waiting for a verdict."
        if args.question_id != trial.open.id:
            return f"The question on screen is {trial.open.id}; judge that one."
        return self._judge(args.verdict)

    async def offer_bargain(self, args: BargainArgs) -> str:
        """Once per audience: offer a hint on the question on screen, at a playful
        price. The hint must not contain the answer. Say the offer with the call;
        then wait for the visitor to accept or decline."""
        trial = self.trial
        if trial is None or trial.open is None:
            return "No question is open to bargain over."
        if self._bargain_used:
            return "Doom bargains once. The offer is spent."
        if self._gives_away(trial.open, args.hint):
            return "That hint gives the answer away. Offer one that points toward it without saying it."
        self._bargain_used = True
        self._bargain = _Bargain(question_id=trial.open.id, hint=args.hint)
        self._show(OfferBargain(price=args.price[:160], hint=args.hint[:160]))
        self._nudge_mood(amusement=0.2)
        return "The scroll is up. They will tap or say accept or decline."

    async def answer_bargain(self, args: BargainAnswerArgs) -> str:
        """The visitor accepted or declined the bargain out loud. If they accepted,
        give the hint in the same response; never the answer."""
        hint = self._bargain.hint if self._bargain else None
        if not self._settle_bargain(args.accepted):
            return "No bargain is waiting."
        return f"Accepted. The hint: {hint}" if args.accepted else "Declined."

    # ─── The Verdict, the Unmasking, the end ───────────────────────────

    async def unmask(self) -> str:
        """The visitor wants to see behind the mask: play the Unmasking. Say one
        short line with the call."""
        if self.act != "verdict":
            return "The Unmasking comes after the verdict."
        self.act = "unmask"
        self._show(EnterScene(scene="unmask"))
        self._show(Camera(shot="wide", seconds=2.0))
        self._show(Unmask())
        self._set_mood(anger=0.1, amusement=0.4, respect=self.mood.respect)
        return (
            "The Unmasking plays: this conversation replayed with its actions and timings. "
            "After a line about how the audience was made, say goodbye and dismiss."
        )

    async def dismiss(self) -> str:
        """End the audience. Say a short goodbye in the same response."""
        if self.act == "dismissed":
            return "Already dismissed."
        self._show(Dismiss())
        self.act = "dismissed"
        landed("Go.")
        return "Dismissed."

    # ─── Screen writes ──────────────────────────────────────────────────

    def _show(self, action: ScreenAction) -> None:
        """Dispatch one action and fold it into the mirror."""
        self.session.dispatch(action)
        mirror = self.screen
        mirror.dispatched.append(action)
        match action:
            case EnterScene():
                mirror.scene = action.scene
            case ShowChapter():
                mirror.chapter = action.chapter_id
                mirror.focus = None
            case Focus():
                mirror.focus = action.part_id
            case ShowMap():
                mirror.map = action.view
            case SetAddress():
                mirror.address_as = action.address_as
            case AskQuestion():
                mirror.question = action.question_id
                self._asked_at = self._clock()
            case JudgeAnswer():
                mirror.question = None
                mirror.doombot_step = action.doombot_step
            case Crown():
                mirror.crowned = True
            case _:
                pass

    def _set_address(self, address: str) -> None:
        self._show(SetAddress(address_as=address))

    def _set_mood(self, *, anger: float, amusement: float, respect: float) -> None:
        self.mood = _MoodState(_clamp(anger), _clamp(amusement), _clamp(respect))
        self._show(
            Mood(anger=self.mood.anger, amusement=self.mood.amusement, respect=self.mood.respect)
        )

    def _nudge_mood(self, *, anger: float = 0, amusement: float = 0, respect: float = 0) -> None:
        m = self.mood
        self._set_mood(
            anger=m.anger + anger, amusement=m.amusement + amusement, respect=m.respect + respect
        )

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

    async def _play(self, beats: list[Beat]) -> AsyncGenerator[Speech, None]:
        while beats:
            beat = beats.pop(0)
            for action in beat.actions:
                self._show(action)
            if beat.line:
                async for event in self.say_line(beat.line, remember=True):
                    yield event

    def _flush(self, beats: list[Beat]) -> None:
        """A turn cut short (the visitor spoke) still leaves the screen right: the
        beats it did not reach are shown, and the model is told which line went
        unsaid."""
        while beats:
            beat = beats.pop(0)
            for action in beat.actions:
                self._show(action)
            if beat.line and not beat.idle_only:
                self.append_note(
                    f"(On screen, not read aloud because the visitor spoke: {beat.line})"
                )

    # ─── Trial mechanics ────────────────────────────────────────────────

    def _open_trial(self) -> None:
        self.act = "trial"
        self.trial = Trial(bank=list(self.content.trivia.questions), rng=self._rng)
        if self.screen.map != "off":
            self._show(ShowMap(view="off"))
        self._show(EnterScene(scene="trial"))
        self._show(Camera(shot="close", seconds=2.0))
        self._set_mood(anger=0.5, amusement=0.0, respect=self.mood.respect)

    def _queue_next_question(self) -> Question | None:
        trial = self.trial
        if trial is None:
            return None
        question = trial.next_question()
        if question is None:
            return None
        self._queue(
            Beat(
                actions=(
                    AskQuestion(
                        question_id=question.id,
                        text=question.text,
                        seconds=QUESTION_SECONDS,
                        number=trial.number,
                        total=trial.length,
                    ),
                ),
                line=question_line(trial.number, trial.length, question.text),
            )
        )
        return question

    def _brief(self, question: Question) -> str:
        """What the model needs to judge ``question``, and only it."""
        trial = self.trial
        assert trial is not None
        accept = "; ".join(question.accept) or "nothing else"
        return (
            f"Question {trial.number} of {trial.length} ({question.id}) is on screen and is read "
            f'out for you after your line: "{question.text}" The answer: {question.answer}. '
            f"Also accept: {accept}. After judging you may use: {question.explain} "
            "Never say or hint the answer before calling judge_answer."
        )

    def _judge(self, verdict: AnswerVerdict) -> str:
        trial = self.trial
        assert trial is not None
        assert trial.open is not None
        if self.elapsed() >= TRIAL_END_S:
            trial.close()
        if self._bargain is not None:
            self._settle_bargain(False)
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
            self._nudge_mood(respect=0.15, anger=-0.1)
        elif verdict == "partial":
            self._nudge_mood(respect=0.05)
        else:
            self._nudge_mood(amusement=0.2, anger=0.1)
        status = f"Judged {verdict}: score {trial.score}, strikes {trial.strikes} of {MAX_STRIKES}."
        if judged.over:
            self._conclude()
            return (
                f"{status} The Trial is over. Doom's verdict ({self.title}) and the offer to "
                "unmask are spoken for you after your line. If they want to see behind the mask, "
                "call unmask; if not, a short goodbye and dismiss."
            )
        nxt = self._queue_next_question()
        if nxt is None:
            self._conclude()
            return f"{status} No questions remain; the verdict is spoken for you."
        return f"{status} {self._brief(nxt)}"

    def _time_out(self, question_id: str) -> bool:
        """The countdown on ``question_id`` ran out: judge it a timeout and queue
        what follows. Ignored for any question but the one open."""
        trial = self.trial
        if self.act != "trial" or trial is None or trial.open is None:
            return False
        if trial.open.id != question_id:
            return False
        answer = trial.open.answer
        self._queue(Beat(line=timeout_line(answer), idle_only=True))
        self._judge("timeout")
        self.append_note(
            f"(The countdown on {question_id} ran out with no answer. Doom judged it a "
            f"timeout; the answer was {answer}. Do not judge {question_id} again.)"
        )
        return True

    def _check_countdown(self) -> None:
        """The brain's own clock, behind the screen's timeout event."""
        trial = self.trial
        if trial is None or trial.open is None or self._asked_at is None:
            return
        if self._clock() >= self._asked_at + QUESTION_SECONDS + TIMEOUT_GRACE_S:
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
            self._nudge_mood(amusement=0.1)
        return True

    def _verdict_due(self) -> bool:
        return self.act in ("summons", "throne", "chronicle", "trial") and not self.screen.crowned

    def _conclude(self, *, spoken: bool = True) -> str:
        """The Verdict: the crest, the crowd's line and the scene now; the spoken
        verdict and the offer to unmask as a beat (unless ``spoken`` is false, at the
        cap, where there is no time left to offer anything). Returns the verdict line."""
        trial = self.trial
        if trial is not None:
            trial.close()
            if self._bargain is not None:
                self._settle_bargain(False)
        score = trial.score if trial is not None else 0
        band = self.content.titles.for_score(score)
        address = self.screen.address_as or DEFAULT_ADDRESS
        self.title = band.title
        self.act = "verdict"
        self._show(EnterScene(scene="verdict"))
        self._show(Camera(shot="orbit", seconds=3.0))
        self._show(Crown(title=band.title, address_as=address, score=score, total=TRIAL_LENGTH))
        self._show(
            CrowdAnnounce(
                text=crowd_text(address, score, TRIAL_LENGTH, band.title), address_as=address
            )
        )
        self._set_mood(anger=0.2, amusement=self.mood.amusement, respect=score / TRIAL_LENGTH)
        line = verdict_line(address, band.crowning)
        if spoken:
            self._queue(Beat(line=f"{line} {unmask_offer_line()}"))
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
            self.append_note(
                "(Doom's time is up. In this reply, one or two short sentences: if the "
                f"verdict was just given, name the title, {self.title}; then a goodbye. "
                "Call dismiss.)"
            )
            self._forced = "dismiss"
            return ToolChoice.only("dismiss")
        if self.act in ("summons", "throne", "chronicle") and elapsed >= CHRONICLE_END_S:
            self.append_note(
                "(Doom's time grows short. In this reply, one line and call begin_trial now.)"
            )
            self._forced = "begin_trial"
            return ToolChoice.only("begin_trial")
        if self.act == "chronicle" and elapsed >= CHRONICLE_NUDGE_S and not self._nudged:
            self._nudged = True
            self.append_note("(Doom's time grows short: after this chapter, begin the Trial.)")
        if self.act == "trial" and elapsed >= TRIAL_END_S and self.trial and not self.trial.closed:
            self.append_note("(Doom's time grows short: the answer you judge now is the last.)")
        return None
