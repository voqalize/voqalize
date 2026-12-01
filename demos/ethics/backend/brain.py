"""EthicsBrain — Sutrava's Speak-Up helpline agent.

An :class:`~voqalize.sdk.openai.OpenAIBrain`. One agent answers the helpline:
she listens first, triages in the first turn or two, quietly closes a
customer-service or HR matter with a written line ("Okay, I've noted this. I'll
pass it to the team…"), and for a genuine ethics or whistleblower concern runs
the case-specific intake of ``data/intake.json`` one question at a time, filling
the workspace on the caller's screen as they speak, until the caller reviews her
write-up and presses Submit. Someone in danger right now hears the call-112 line
first, and the report is still taken.

The graph drives everything (:mod:`.intake`): the visible steps of the track
and category, the next unanswered question, when the report is ready, its
priority and routing. The brain keeps its own mirror of the answers, updated
from its moves and from the page's events (``intake.changed``,
``person.changed``, ``evidence.changed``, ``contact.changed``,
``case.submitted``, ``case.noted``), and puts a [Report] note before each of the
caller's turns: what is filled and what to ask next, so the model fills and asks
in one response.

Every move on screen is a Stage move (``frontend/src/stage/scene.json``). The
tools send them with :meth:`Stage.send` and return at once (a tool announces and
returns); under each fill is a landed line with the next question, said only when
the model's turn said nothing (the floor ``FallbackLine`` gives other demos, kept
here so it never doubles a line the brain owes, such as the call-112 line). The danger line, the review read-back, the
service and HR close and the reference and PIN are the brain's own written lines
(:mod:`.lines`). Only ``read_report`` waits for its result.

The caller's name, email and phone are typed on the page, never asked, heard,
filled or read back (X9): ``contact.changed`` carries only that they did. Amounts
said in words ("dedh lakh", "15k") reach the model as rupees and are checked
again in the amount tool (:mod:`.spoken`, X8).
"""

from __future__ import annotations

import contextlib
import re
from collections.abc import AsyncGenerator, Callable
from contextvars import ContextVar
from dataclasses import dataclass
from typing import Any, Literal

from loguru import logger
from openai import AsyncOpenAI
from pydantic import BaseModel, Field
from voqalize_demos import PATIENCE, configure_soon, needs_result_now

from voqalize.sdk import (
    Action,
    AppEvent,
    AppEvents,
    RequestRejected,
    RTVIMessage,
    Session,
    Speech,
    SpeechChunk,
    SpeechStart,
    UserIdle,
    UserMessage,
)
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.stage import Mirror, Move, Stage
from voqalize.sdk.stage.wire import StageEvent, StageHello, StageProgress, StageResult
from voqalize.sdk.wire import Config, IdleConfig, RedialConfig, SttConfig, TtsConfig

from . import intake as g
from .lines import ASK_ANY, ASK_HI, GREETING, LANDED, NUDGE, SAID
from .persona import PERSONA, Persona
from .prompt import system_instruction
from .rejoin import Rejoin
from .spoken import SpokenAmounts, amounts_note, inr, reconcile
from .stage_gen import MOVES as STAGE_MOVES
from .stage_gen import SPEC

MODEL = "gpt-6.1-terra"
REASONING = "medium"

#: The quiet spell before the agent may speak up by itself, and how short it gets
#: while it has a line to say (the reference and PIN, a language switch).
_IDLE_MS = 15000
_SAY_NOW_MS = 400

_DEVANAGARI = re.compile(r"[ऀ-ॿ]")
#: A phone number or an email said aloud: never used, never repeated (X9).
_SPOKEN_PHONE = re.compile(r"(?:\d[\s-]?){10,}")
_SPOKEN_EMAIL = re.compile(r"\S+@\S+\.\S+|\b(?:at the rate|at gmail|gmail dot|dot com)\b", re.I)

for _table in (*GREETING.values(), *SAID.values(), *NUDGE.values(), ASK_ANY):
    assert set(PERSONA.languages) <= set(_table), "a persona language has no written line"
for _row in LANDED.values():
    assert set(PERSONA.languages) <= set(_row), "a persona language has no landed line"

Track = Literal["ethics", "danger", "service", "hr"]
Category = Literal[
    "posh",
    "bribery",
    "fraud",
    "coi",
    "safety",
    "labour",
    "harassment",
    "data",
    "retaliation",
    "product",
    "conduct",
]

#: Text written for a required text field the caller cannot answer.
_NOT_KNOWN = "Not known to the reporter."
#: The option id a required choice gets when the caller would rather not say.
PREFER_NOT = "prefer_not_to_say"


@dataclass
class _Owed:
    """One turn's record: how many units of the model's speech went out, and the
    brain's own line the turn ends on (Fashio's pattern)."""

    starts: int = 0
    text: str = ""
    line: str | None = None
    #: The landed kind of the last fill, for the floor under a silent turn.
    floor: str | None = None


async def _counted(
    turn: AsyncGenerator[Speech, None], record: _Owed
) -> AsyncGenerator[Speech, None]:
    try:
        async for s in turn:
            if isinstance(s, SpeechStart):
                record.starts += 1
            elif isinstance(s, SpeechChunk):
                record.text += s.text
            yield s
    finally:
        await turn.aclose()


_OWED: ContextVar[_Owed | None] = ContextVar("ethics_owed", default=None)


def floor(kind: str) -> None:
    """Beside a fill: the floor under a turn that said nothing (a landed line and
    the next question), said only when the model's turn was silent and no step
    owes a line of its own."""
    if (record := _OWED.get()) is not None:
        record.floor = kind


def say(line: str) -> None:
    """Beside a step the brain answers itself: the line the turn ends on, said
    straight after the model's few words. The last step of a turn wins."""
    if (record := _OWED.get()) is not None:
        record.line = line


class LanguageChanged(Action):
    """The call's language moved: the page's EN / हिंदी toggle follows."""

    language: str


class LanguageRequested(AppEvent):
    """The caller pressed the other language on the toggle mid-call."""

    language: str = "en"
    by: str = "visitor"


_EVENTS = AppEvents(LanguageRequested, StageResult, StageHello, StageProgress, StageEvent)


# ─── Tool parameters ──────────────────────────────────────────────────────────


class BeginRequest(BaseModel):
    track: Track = Field(
        description="ethics: a genuine ethics or whistleblower concern. danger: someone is in "
        "danger right now. service: a customer-service matter. hr: an HR request with no misconduct."
    )
    description: str | None = Field(
        default=None,
        description="ethics or danger: what happened, in their words, neutral, first person kept.",
    )
    category: Category | None = Field(
        default=None, description="ethics or danger: the category, if it is already clear."
    )
    issue_types: list[str] | None = Field(
        default=None, description="Issue type ids of that category."
    )
    kind: str | None = Field(
        default=None,
        description="service: the service_kind option id (delayed, not_delivered, …); hr: the "
        "hr_kind option id (salary, leave, …).",
    )


class CategoryRequest(BaseModel):
    category: Category
    issue_types: list[str] | None = Field(
        default=None, description="Issue type ids of that category: kickbacks, bribery, theft…"
    )


class ChooseRequest(BaseModel):
    field: str = Field(description="A choice or multi field id: relationship, posh_nature, …")
    options: list[str] = Field(
        description="Option ids; one for a choice, the full set for a multi."
    )


class WriteRequest(BaseModel):
    field: str = Field(description="A text field id: description, brib_linked, data_how, outcome…")
    text: str = Field(description="In their words, neutral, first person kept as said.")
    mode: Literal["replace", "append"] = "replace"


class NumberRequest(BaseModel):
    field: str = Field(
        description="brib_amount, fraud_amount, coi_value (rupees), safety_exposed, "
        "labour_workers, data_count (people)."
    )
    value: int = Field(
        description="Whole rupees for an amount (dedh lakh is 150000), else a count."
    )
    approx: bool = Field(default=True, description="They guessed or said roughly.")


class WhenRequest(BaseModel):
    kind: Literal["date", "period", "ongoing", "unsure"]
    start: str | None = Field(default=None, description="YYYY-MM-DD or YYYY-MM.")
    end: str | None = Field(default=None, description="YYYY-MM-DD or YYYY-MM, a period's end.")
    note: str | None = Field(default=None, description="As said when vague: 'around Diwali'.")


class PlaceRequest(BaseModel):
    place: str = Field(
        description="The place as they said it ('the Peenya factory', 'Indiranagar store', "
        "'ST-BLR-07'), or empty when only a city is known."
    )
    field: Literal["where", "store", "hr_unit"] = "where"
    city: str | None = None
    pin: str | None = Field(default=None, description="Six-digit PIN code, if they said it.")
    note: str | None = Field(default=None, description="Where exactly: 'cutting floor, line 4'.")


class PersonRequest(BaseModel):
    kind: Literal["subject", "witness", "affected"] = Field(
        description="subject: the person reported; witness; affected: the person it happened to."
    )
    role: str = Field(description="Their role as said: 'line supervisor', 'store manager'.")
    name: str | None = Field(default=None, description="Only if the caller said it.")
    unit: str | None = Field(default=None, description="Their unit or place, as said.")
    note: str | None = None


class AnonymityRequest(BaseModel):
    mode: Literal["named", "confidential", "anonymous"]


class StepRequest(BaseModel):
    step: str = Field(description="A step id of the open track: evidence, when, people, review…")


class EvidenceRequest(BaseModel):
    text: str = Field(description="The evidence that exists but is not uploaded, as they said it.")


class SkipRequest(BaseModel):
    step: str = Field(description="The step they don't know or would rather not answer.")


class ReviewRequest(BaseModel):
    title: str = Field(description="A neutral one-line case title, no names.")
    summary: str = Field(
        description="The executive summary for the investigating officer, 3 to 6 sentences, "
        "neutral, only what was said, people by role."
    )
    timeline: list[str] = Field(description="Events in order, each 'when | what'.")
    statements: list[str] | None = Field(
        default=None, description="Up to three key statements in their own words, verbatim."
    )
    triage: list[str] = Field(
        description="Why it is a genuine concern: specificity, corroboration signals."
    )
    next_steps: list[str] = Field(description="Suggested next steps for the investigation.")
    questions: list[str] = Field(description="Questions the investigator should answer.")
    short_version: str = Field(
        description="3 or 4 plain sentences of the write-up, in the call's language, read back to them."
    )


class NotedRequest(BaseModel):
    summary: str = Field(description="One or two neutral sentences of what they need.")
    order_ref: str | None = Field(default=None, description="An order number exactly as said.")


class LanguageRequest(BaseModel):
    language: Literal["english", "hindi"]


class NoArgs(BaseModel):
    pass


def _canonical(path: str) -> str:
    p = path.partition("?")[0].split("#", 1)[0]
    p = re.sub(r"^/demos/ethics", "", p) or "/"
    return p.rstrip("/") or "/"


def _spell_ref(ref: str) -> str:
    """A reference read slowly: letters one by one, digits in small groups
    ("SPK-24051" → "S P K, 2 4 0, 5 1")."""
    parts: list[str] = []
    for chunk in re.split(r"[-\s]+", ref.strip()):
        if chunk.isdigit():
            parts.append(_spell_digits(chunk))
        elif chunk:
            parts.append(" ".join(chunk.upper()))
    return ", ".join(parts)


def _spell_digits(digits: str) -> str:
    """Digits one by one, in groups of three ("481290" → "4 8 1, 2 9 0")."""
    groups = [digits[i : i + 3] for i in range(0, len(digits), 3)]
    return ", ".join(" ".join(gr) for gr in groups)


def _short(value: Any) -> str:
    if isinstance(value, list):
        items: list[Any] = value  # pyright: ignore[reportUnknownVariableType]
        return "[" + ", ".join(_short(v) for v in items) + "]"
    if isinstance(value, dict):
        d: dict[str, Any] = value  # pyright: ignore[reportUnknownVariableType]
        return "{" + ", ".join(f"{k} {_short(v)}" for k, v in d.items() if g.is_set(v)) + "}"
    text = str(value)
    return text if len(text) <= 80 else text[:77] + "..."


#: What a brain holds for one socket only. Everything else a call built is carried
#: to the brain a redial starts (rejoin.py).
_PER_SOCKET = frozenset({"_session", "_awaiting"})


class EthicsBrain(OpenAIBrain):
    """One per session: the track, the answers, the people and evidence as
    reported, the anonymity choice, the step in front, the review."""

    def __init__(
        self, *, client: AsyncOpenAI, model: str = MODEL, persona: Persona = PERSONA
    ) -> None:
        super().__init__(
            client=client,
            system_instruction=system_instruction(persona),
            model=model,
            reasoning=REASONING,
        )
        self.persona = persona
        self.lang = persona.default_language
        self.path = "/"
        self.track: str | None = None
        #: The intake answers by field id (intake.py's shape).
        self.answers: dict[str, Any] = {}
        #: Steps they skipped or declined: never asked again.
        self.passed: set[str] = set()
        self.step: str | None = None
        self.evidence: list[str] = []
        self.evidence_described: str | None = None
        self.contact_given = False
        self.review_sent: dict[str, Any] | None = None
        self.noted_sent: dict[str, Any] | None = None
        #: The page's answers once filed: reference (and the kind).
        self.filed: dict[str, str] | None = None
        self.nudged: set[str] = set()
        self.turns = 0
        #: The turn the track was opened on (a service or HR matter closes soon after).
        self.begun_at = 0
        self._say_next: Callable[[], str] | None = None
        self.stage = Stage(
            dispatch=lambda a: self.session.dispatch(a),
            moves=STAGE_MOVES,
            resolve=self._resolve,
            mirror=Mirror(SPEC),
        )
        self._spoken = SpokenAmounts(lambda: self.lang)
        #: The caller's last few turns, as heard: what an amount is checked against.
        self._heard_recent: list[str] = []
        self._rejoined = False
        self._resumed = False
        #: How many floors were said: the acknowledgement varies.
        self._floors = -1

    # ─── Session ────────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        """The persona's voice for the call's language on both legs. A redial on a
        call this process still holds adopts it as it was, with no second hello."""
        prior = REJOIN.take(session.id)
        self._rejoined = False
        if prior is not None and prior is not self:
            self._adopt(prior)
            self._rejoined = True
            logger.info("ethics: rejoined call {} after its socket dropped", session.id)
        else:
            init: dict[str, Any] = dict(session.init or {})
            self.lang = self.persona.tag(str(init.get("lang") or init.get("language") or ""))
            self.path = _canonical(str(init.get("page") or "/"))
            self._seed(init.get("intake"))
        REJOIN.hold(session.id, self)
        await session.configure(
            Config(
                stt=SttConfig(language=self.persona.language(self.lang), patience=PATIENCE),
                tts=TtsConfig(
                    voice=self.persona.voice(self.lang), language=self.persona.language(self.lang)
                ),
                idle=IdleConfig(timeout_ms=_IDLE_MS),
                redial=RedialConfig(enabled=True) if session.can_redial else None,
            )
        )
        logger.info("ethics: session on {} in {} (track {})", self.path, self.lang, self.track)

    def _seed(self, raw: Any) -> None:
        """A workspace already open in this tab (``init.intake``)."""
        if not isinstance(raw, dict):
            return
        data: dict[str, Any] = raw  # pyright: ignore[reportUnknownVariableType]
        track = data.get("track")
        if track in g.TRACKS:
            self.track = str(track)
            self._resumed = True
        if isinstance(data.get("answers"), dict):
            self.answers.update(data["answers"])
        if data.get("step"):
            self.step = str(data["step"])

    async def on_session_end(self, session: Session) -> None:
        REJOIN.dropped(session.id, self)

    def _adopt(self, prior: EthicsBrain) -> None:
        """Take over ``prior``'s call: every piece of state but its socket's."""
        self.__dict__.update({k: v for k, v in prior.__dict__.items() if k not in _PER_SOCKET})
        prior.__dict__ = self.__dict__

    async def greet(self, session: Session) -> str | None:
        """Written, not generated, and never asks who they are. A rejoined call
        opens silently."""
        if self._rejoined:
            return None
        key = "resume" if self._resumed else "open"
        return GREETING[key][self.lang].format(name=self.persona.name)

    # ─── The turn ───────────────────────────────────────────────────────

    def on_user_message(self, session: Session, msg: UserMessage) -> AsyncGenerator[Speech, None]:
        return self._spoken.wrap(self._answer(session, msg))

    async def _answer(self, session: Session, msg: UserMessage) -> AsyncGenerator[Speech, None]:
        self.turns += 1
        self._heard_recent = [*self._heard_recent[-2:], msg.text]
        self.stage.visitor_spoke()
        self._settle_expired()
        if self.lang != "hi" and "hi" in self.persona.languages and _DEVANAGARI.search(msg.text):
            await session.configure(self._speaking("hi"))
        self.append_note(self.report_note())
        self.append_note(msg.text)
        if _SPOKEN_PHONE.search(msg.text) or _SPOKEN_EMAIL.search(msg.text):
            self.append_note(
                "[They said a phone number or an email aloud. Never repeat it, write it or use "
                "it: they type their own contact on the anonymity card, if they want to.]"
            )
        elif (said := amounts_note(msg.text)) is not None:
            self.append_note(said)
        if (
            self.track in ("service", "hr")
            and self.noted_sent is None
            and self.turns - self.begun_at >= 1
        ):
            self.append_note(
                "[This is a service or HR matter: close it now with close_noted in this "
                "response (with the order number if they gave one).]"
            )
        async for speech in self.respond(session):
            yield speech

    async def respond(self, session: Session) -> AsyncGenerator[Speech, None]:
        """The model's turn with its cues sent to the page; a landed line under a
        turn that filled the screen in silence; and the brain's own line a step
        owes, said straight after."""
        record = _Owed()
        token = _OWED.set(record)
        try:
            async for event in _counted(self.stage.cued(super().respond(session)), record):
                yield event
            line = record.line
            if line is None and record.starts == 0 and record.floor is not None:
                # The model filled the screen and said nothing: the landed line and
                # the next question, so the caller is never left in silence.
                nxt = self._next_line()
                if record.floor == "evidence" and nxt == self._ask("evidence"):
                    line = nxt  # the question already says where to drop the files
                else:
                    options = LANDED[record.floor][self.lang]
                    self._floors += 1
                    line = f"{options[self._floors % len(options)]} {nxt}".strip()
                logger.warning("ethics: a silent turn; the brain says {!r}", line)
            elif (
                line is None
                and record.floor is not None
                and self.track in ("ethics", "danger")
                and self.review_sent is None
                and not record.text.rstrip().endswith("?")
                and not self.next_up()
                and g.ready(self.track, self.answers)
            ):
                # The last answer is in and the model did not offer the write-up:
                # the brain leads to it (X4).
                line = SAID_ALL_DONE[self.lang]
            if line is not None:
                async for event in self.stage.cued(self.say_line(line, remember=True)):
                    yield event
        finally:
            with contextlib.suppress(ValueError):
                _OWED.reset(token)
        self.stage.end_turn()

    def on_user_idle(self, session: Session, idle: UserIdle) -> AsyncGenerator[Speech, None]:
        return self._spoken.wrap(self._idle(session))

    async def _idle(self, session: Session) -> AsyncGenerator[Speech, None]:
        """A quiet spell: a line the brain owes (the reference and PIN), else one
        gentle nudge per spot (the review, the evidence step, the contact card)."""
        self._settle_expired()
        configure_soon(session, Config(idle=IdleConfig(timeout_ms=_IDLE_MS)))
        line, self._say_next = self._say_next, None
        if line is not None:
            text = line()
        else:
            text = self._nudge()
        if text:
            async for event in self.say_line(text, remember=True):
                yield event

    def _nudge(self) -> str | None:
        spot: str | None = None
        if self.filed is not None or self.noted_sent is not None:
            return None
        if self.review_sent is not None:
            spot = "review"
        elif self.step == "evidence" and not self.evidence:
            spot = "evidence"
        elif self.answers.get("anonymity") in ("named", "confidential") and not self.contact_given:
            spot = "contact"
        if spot is None or spot in self.nudged:
            return None
        self.nudged.add(spot)
        return NUDGE[spot][self.lang]

    def _say_soon(self, line: Callable[[], str]) -> None:
        self._say_next = line
        configure_soon(self.session, Config(idle=IdleConfig(timeout_ms=_SAY_NOW_MS)))

    # ─── What the model reads before each turn ──────────────────────────

    def _ask(self, step: str) -> str:
        """The question for a step, in the call's language."""
        if self.lang == "hi":
            return ASK_HI.get(step) or ASK_ANY["hi"]
        ask = str((g.field(step) or {}).get("ask") or "")
        return ask if ask and not ask.startswith("(") else ASK_ANY["en"]

    def next_up(self) -> list[str]:
        return g.next_steps(self.track, self.answers, self.passed)

    def _next_line(self) -> str:
        """The next question, or, with nothing left, the offer to write it up."""
        if self.track in ("service", "hr") and self.noted_sent is None:
            nxt = [s for s in self.next_up() if s not in ("service_kind", "hr_kind")]
            return self._ask(nxt[0]) if nxt else ""
        nxt = self.next_up()
        if nxt:
            return self._ask(nxt[0])
        if g.ready(self.track, self.answers) and self.review_sent is None:
            return SAID_ALL_DONE[self.lang]
        return ""

    def _filled(self) -> str:
        out: list[str] = []
        for k, v in self.answers.items():
            if not g.is_set(v) or k == "people_none":
                continue
            out.append(f"{k} {_short(v)}")
        if self.answers.get("people_none"):
            out.append("people: no one else")
        if self.evidence:
            out.append(f"evidence files {', '.join(self.evidence)}")
        if self.evidence_described:
            out.append(f"evidence described {_short(self.evidence_described)}")
        return "; ".join(out) or "nothing yet"

    def report_note(self) -> str:
        """The [Report] note: the track, what is filled, what to ask next."""
        language = self.persona.labels[self.lang]
        if self.track is None:
            return (
                "[Report: not opened yet. Listen, then triage: service, hr, ethics or danger.] "
                f"[Language: {language}]"
            )
        label = g.TRACKS[self.track]["label"]
        parts = [f"track {self.track} ({label})", f"filled: {self._filled()}"]
        if self.filed is not None:
            parts.append(f"FILED as {self.filed.get('ref', '')}; nothing more to fill")
        elif self.noted_sent is not None:
            parts.append("noted and filed for the team; close politely")
        else:
            nxt = self.next_up()
            if nxt:
                asks = "; ".join(f"{s} ({(g.field(s) or {}).get('ask') or ''!s})" for s in nxt[:3])
                parts.append(f"next to ask, in order: {asks}")
            if self.track in ("ethics", "danger"):
                miss = g.missing(self.track, self.answers)
                if miss:
                    parts.append(f"still required before review: {', '.join(miss)}")
                elif nxt:
                    parts.append("ready for review once the optional questions are asked")
                elif self.review_sent is None:
                    parts.append("everything is answered: call review now, in this response")
                else:
                    parts.append("ready for review")
                t = g.triage(self.track, self.answers)
                if t.priority:
                    parts.append(
                        f"priority {t.priority} ({'; '.join(t.reasons)}), routing "
                        f"{', '.join(g.team_label(x) for x in t.routing)}"
                    )
            if self.review_sent is not None:
                parts.append("the review is on screen; they press Submit")
        if self.passed:
            parts.append(f"skipped: {', '.join(sorted(self.passed))}")
        note = f"[Report: {'. '.join(parts)}.]"
        anon = self.answers.get("anonymity")
        if anon == "anonymous":
            note += (
                " [They chose to stay anonymous: never ask for or repeat their name or contact.]"
            )
        elif anon in ("named", "confidential"):
            typed = "typed their contact" if self.contact_given else "not typed their contact yet"
            note += f" [Anonymity {anon}: they type their own name and contact; they have {typed}.]"
        return f"{note} [Language: {language}]"

    # ─── Stage ──────────────────────────────────────────────────────────

    def _resolve(self, move: Move, args: list[str]) -> list[str] | None:
        """A ``{show: …}`` cue names a step of the open track or a thing the page
        knows, or is dropped."""
        if move.id == "intake.show" and args:
            known = {
                *g.visible_steps(self.track, self.answers),
                "review",
                "submit",
                "reference",
                "pin",
                "danger",
                "evidence",
            }
            return args if args[0] in known else None
        return args

    def _send(self, move: str, args: dict[str, Any]) -> str:
        """Send a move now, in order (the page runs its moves one at a time)."""
        clean = {k: v for k, v in args.items() if v is not None}
        return self.stage.send(move, clean, queue=False)

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        event = _EVENTS.parse(msg)
        if event is None:
            return
        if isinstance(event, LanguageRequested):
            await self._requested(session, event.language)
            return
        if isinstance(event, StageEvent):
            note = self._event(event)
        elif isinstance(event, StageResult):
            result = self.stage.handle(event)
            note = None if result is None else self._settle(result)
        else:
            self.stage.handle(event)
            note = None
        if note is not None:
            logger.info("ethics: {}", note)
            self.append_note(note)

    def _event(self, event: StageEvent) -> str | None:
        """Fold what the page reports into the brain's mirror; the line the model reads."""
        folded = self.stage.handle(event)
        data = event.data
        visitor = event.by == "visitor"
        match event.name:
            case "screen.viewed":
                self.path = _canonical(str(data.get("path") or "/"))
                return None
            case "intake.opened":
                if data.get("track") in g.TRACKS:
                    self.track = str(data["track"])
            case "intake.step_opened":
                if data.get("step"):
                    self.step = str(data["step"])
            case "intake.changed":
                self._changed(data)
            case "person.changed":
                count = int(data.get("count") or 0)
                people: list[dict[str, Any]] = list(self.answers.get("people") or [])
                if count < len(people):
                    people = people[:count]
                while count > len(people):
                    people.append({"kind": "subject", "role": "added on screen"})
                self.answers["people"] = people
                if count:
                    self.answers.pop("people_none", None)
            case "evidence.changed":
                self.evidence = [str(n) for n in data.get("names") or []]
                self.answers["evidence"] = list(self.evidence)
            case "contact.changed":
                # Only that they typed or cleared it: the words never leave the page (X9).
                self.contact_given = "cleared" not in str(data.get("label") or "")
                return (
                    "[They typed their name and contact on the card themselves. Never ask for "
                    "it or read it back.]"
                    if self.contact_given
                    else "[They cleared their contact on the card.]"
                )
            case "case.submitted":
                ref = str(data.get("ref") or "")
                pin = str(data.get("pin") or "")
                self.filed = {"ref": ref, "kind": str(data.get("kind") or "ethics")}
                self.stage.take_reaction()
                self._say_soon(lambda: self._submitted_line(ref, pin))
                return (
                    f"[Submitted: the report is filed as {ref}. The brain reads the reference "
                    "and PIN to them now; never repeat the PIN.]"
                )
            case "case.noted":
                self.filed = {
                    "ref": str(data.get("ref") or ""),
                    "kind": str(data.get("kind") or ""),
                }
                return f"[Filed for the team as {self.filed['ref']}.]"
            case _:
                pass
        if folded is None or not visitor:
            return None
        return folded.note

    def _changed(self, data: dict[str, Any]) -> None:
        name = str(data.get("field") or "")
        if not name:
            return
        values = data.get("values")
        value = values if values is not None else data.get("value")
        if name == "category":
            self.answers["category"] = value
            if values is not None and data.get("value") is not None:
                self.answers["category"] = data["value"]
                self.answers["issue_types"] = values
            return
        if name == "when" and isinstance(value, str):
            kinds = {k["id"] for k in g.GRAPH["when_kinds"]}
            value = {"kind": value} if value in kinds else {"kind": "date", "start": value}
        if name in ("where", "store", "hr_unit") and isinstance(value, str):
            value = {"unit_code": value} if value in g.UNIT_BY_CODE else {"city": value}
        if name == "people":
            # People come by person.changed; "none" is the "no one else" choice.
            none = value == "none" or (isinstance(value, list) and "none" in value)
            if none:
                self.answers["people_none"] = True
            else:
                self.answers.pop("people_none", None)
            return
        if name == "evidence_note":
            self.evidence_described = str(value or "") or None
            return
        self.answers[name] = value
        self.passed.discard(name)

    def _settle_expired(self) -> None:
        for result in self.stage.expire():
            if (note := self._settle(result)) is not None:
                self.append_note(note)

    def _settle(self, result: StageResult) -> str | None:
        """A move that did not land is told to the model, with what the page offers."""
        why = "; ".join(
            r.why + (f" (options: {', '.join(r.options)})" if r.options else "")
            for r in result.refused
        )
        if result.moved or result.outcome in ("applied", "partial", "undone"):
            return None
        return (
            f"[Your {result.move} move did not land ({result.detail or result.outcome}"
            + (f"; {why}" if why else "")
            + "). Never say it did.]"
        )

    # ─── Words ──────────────────────────────────────────────────────────

    def _said(self, key: str, **kw: Any) -> str:
        return SAID[key][self.lang].format(**kw)

    def _and(self, items: list[str]) -> str:
        word = " और " if self.lang == "hi" else " and "
        if not items:
            return ""
        return items[0] if len(items) == 1 else ", ".join(items[:-1]) + word + items[-1]

    def _submitted_line(self, ref: str, pin: str) -> str:
        teams = [re.sub(r"\s*\(.*?\)", "", g.team_label(t)) for t in self.routing()]
        route = self._said("route", teams=self._and(teams)) if teams else ""
        anon = self._said("anon") if self.answers.get("anonymity") == "anonymous" else ""
        return self._said(
            "submitted",
            ref=_spell_ref(ref),
            pin=_spell_digits(re.sub(r"\D", "", pin)),
            route=route,
            anon=anon,
        )

    def _landed(self, kind: str = "noted") -> None:
        """The floor under a silent turn: the landed line and the next question."""
        floor(kind)

    def routing(self) -> list[str]:
        return g.routing(self.track, self.answers)[0]

    def priority(self) -> str | None:
        return g.priority(self.track, self.answers)[0]

    def _result(self, done: str) -> str:
        """What a fill tool returns: what it did, and what to ask next."""
        nxt = self.next_up()
        tail = (
            f" Next: {nxt[0]} — ask: {self._ask(nxt[0])!r}."
            if nxt
            else (" Ready for review." if g.ready(self.track, self.answers) else "")
        )
        return done + tail

    def _open(self) -> str | None:
        """Refusal when no workspace is open yet."""
        if self.track is None:
            return "No report is open yet: call begin with the track first."
        return None

    def _visible(self, fid: str) -> str | None:
        """Refusal for a field the open track does not show now."""
        if (err := self._open()) is not None:
            return err
        if g.field(fid) is None:
            return f"No field {fid!r}."
        steps = g.visible_steps(self.track, self.answers)
        if fid in steps or (fid == "reported_outcome" and g.shown(fid, self.track, self.answers)):
            return None
        in_category = any(fid in c["questions"] for c in g.CATEGORIES.values())
        if in_category and not self.answers.get("category"):
            return f"{fid} is a category question: set the category first."
        return f"{fid} is not a step now. Steps: {', '.join(steps)}."

    # ─── Tools: the track ───────────────────────────────────────────────

    async def begin(self, request: BeginRequest) -> str:
        """Open the case workspace for a track (the call moves aside and the first
        step opens) and fill what is already clear: the description and category
        of a concern, or the kind of a service or HR matter. In the same response,
        also fill everything else they already said. Calling it again switches the
        track and keeps what was filled. For danger, say nothing first: it says the
        call-112 line itself."""
        track = request.track
        if self.filed is not None or self.noted_sent is not None:
            return "This contact is already filed; nothing more to open."
        switched = self.track is not None and self.track != track
        self.track = track
        self.begun_at = self.turns
        self._send("intake.begin", {"track": track})
        self.step = next(iter(g.visible_steps(track, self.answers)), None)
        done: list[str] = []
        if track in ("ethics", "danger"):
            if request.description:
                done.append(
                    await self.write(WriteRequest(field="description", text=request.description))
                )
            if request.category:
                done.append(
                    await self.set_category(
                        CategoryRequest(category=request.category, issue_types=request.issue_types)
                    )
                )
        elif request.kind:
            fid = "service_kind" if track == "service" else "hr_kind"
            done.append(await self.choose(ChooseRequest(field=fid, options=[request.kind])))
        if track == "danger":
            say(self._said("danger"))
        else:
            self._landed("begin")
        steps = ", ".join(g.visible_steps(track, self.answers))
        head = f"{'Switched to' if switched else 'Opened'} the {track} track. Steps: {steps}."
        if track in ("service", "hr"):
            head += (
                " Ask at most one detail if useful, then call close_noted on their next turn "
                "(or now, if there is nothing to ask)."
            )
        return self._result(" ".join([head, *(d.split(" Next:")[0] for d in done)]))

    async def set_category(self, request: CategoryRequest) -> str:
        """Set what the concern is about (and its issue types), which adds that
        category's questions to the steps."""
        if (err := self._open()) is not None:
            return err
        if self.track not in ("ethics", "danger"):
            return "Categories are for a genuine concern: call begin with ethics first."
        cat = g.CATEGORIES[request.category]
        issues = [i for i in request.issue_types or [] if i in cat["issue_types"]]
        bad = [i for i in request.issue_types or [] if i not in cat["issue_types"]]
        self.answers["category"] = request.category
        self.answers["issue_types"] = issues
        self._send(
            "intake.category",
            {"category": request.category, "issue_types": issues or None},
        )
        self._landed()
        extra = f" Not in this category, dropped: {', '.join(bad)}." if bad else ""
        return self._result(
            f"Category {cat['label']}; its questions: {', '.join(cat['questions'])}.{extra}"
        )

    async def choose(self, request: ChooseRequest) -> str:
        """Select the option(s) of a choice or multi field from what they said."""
        fid = request.field
        if (err := self._visible(fid)) is not None:
            return err
        f = g.FIELDS[fid]
        if f["step"] not in ("choice", "multi"):
            return f"{fid} is a {f['step']} step, not a choice."
        ids = {o["id"] for o in g.options(fid)}
        picked = [o for o in request.options if o in ids]
        if not picked or len(picked) < len(request.options):
            return f"Unknown option for {fid}. Options: {', '.join(sorted(ids))}."
        if f["step"] == "choice":
            picked = picked[:1]
        self.answers[fid] = picked if f["step"] == "multi" else picked[0]
        self.passed.discard(fid)
        self._send("intake.choose", {"field": fid, "options": picked})
        self._landed()
        labels = ", ".join(g.option_label(fid, o) for o in picked)
        return self._result(f"{fid}: {labels}.")

    async def write(self, request: WriteRequest) -> str:
        """Write into a text field (the description in their words, a detail);
        append when they add to it."""
        fid = request.field
        if (err := self._visible(fid)) is not None:
            return err
        if g.FIELDS[fid]["step"] != "text":
            return f"{fid} is a {g.FIELDS[fid]['step']} step, not text."
        text = request.text.strip()
        before = str(self.answers.get(fid) or "")
        if request.mode == "append" and text in before:
            return self._result(f"{fid} already has that.")
        self.answers[fid] = f"{before} {text}".strip() if request.mode == "append" else text
        self.passed.discard(fid)
        self._send("intake.text", {"field": fid, "text": text, "mode": request.mode})
        self._landed()
        return self._result(f"{fid} written.")

    async def set_number(self, request: NumberRequest) -> str:
        """Set an amount in rupees or a count of people."""
        fid = request.field
        if (err := self._visible(fid)) is not None:
            return err
        if g.FIELDS[fid]["step"] not in ("amount", "number"):
            return f"{fid} is not a number."
        value, fixed = request.value, None
        if g.FIELDS[fid]["step"] == "amount":
            value, fixed = reconcile(request.value, self._heard_recent[::-1])
        self.answers[fid] = value
        self.passed.discard(fid)
        self._send("intake.number", {"field": fid, "value": value, "approx": request.approx})
        self._landed()
        shown = inr(value) if g.FIELDS[fid]["step"] == "amount" else str(value)
        return self._result(
            f"{fid}: {'about ' if request.approx else ''}{shown}." + (f" {fixed}" if fixed else "")
        )

    async def set_when(self, request: WhenRequest) -> str:
        """Fill when it happened: a date, a period, ongoing, or not sure."""
        if (err := self._visible("when")) is not None:
            return err
        when = request.model_dump(exclude_none=True)
        self.answers["when"] = when
        self.passed.discard("when")
        self._send("intake.when", when)
        self._landed()
        return self._result(f"when: {_short(when)}.")

    async def set_place(self, request: PlaceRequest) -> str:
        """Fill a place step from the place as they said it: the brain finds the
        unit (factory, store, warehouse, vendor) in the company's list."""
        fid = request.field
        if (err := self._visible(fid)) is not None:
            return err
        found = g.find_units(request.place) if request.place.strip() else []
        place: dict[str, Any] = {"field": fid, "pin": request.pin, "note": request.note}
        detail = ""
        if len(found) == 1:
            u = found[0]
            place.update(unit_code=u["code"], city=u.get("city"))
            detail = f"{g.unit_line(u)}."
        else:
            cities = {str(u.get("city")) for u in found}
            city = request.city or (next(iter(cities)) if len(cities) == 1 else None)
            place.update(city=city, note=request.note or (request.place or None))
            if found:
                detail = (
                    "Not sure which unit; recorded the city and their words. Ask which one: "
                    + "; ".join(g.unit_line(u) for u in found[:6])
                    + "."
                )
            else:
                detail = "No unit of the company matches; recorded the city and their words."
        args = {k: v for k, v in place.items() if v is not None}
        self.answers[fid] = {k: v for k, v in args.items() if k != "field"}
        self.passed.discard(fid)
        self._send("intake.where", args)
        self._landed()
        return self._result(f"{fid}: {detail}")

    async def add_person(self, request: PersonRequest) -> str:
        """Add a person to the People step: a subject (the person reported), a
        witness or the affected person, by role, with a name only if they said one."""
        if (err := self._visible("people")) is not None:
            return err
        unit_code: str | None = None
        if request.unit:
            found = g.find_units(request.unit)
            unit_code = found[0]["code"] if len(found) == 1 else None
        person = {
            "kind": request.kind,
            "role": request.role,
            "name": request.name or None,
            "unit_code": unit_code,
            "note": request.note or None,
        }
        clean = {k: v for k, v in person.items() if v is not None}
        people: list[dict[str, Any]] = list(self.answers.get("people") or [])
        same = next(
            (
                i
                for i, p in enumerate(people)
                if p.get("role") == request.role and p.get("name") == (request.name or None)
            ),
            None,
        )
        if same is None:
            people.append(clean)
        else:
            people[same] = clean
        self.answers["people"] = people
        self.answers.pop("people_none", None)
        self._send("intake.person", clean)
        self._landed()
        return self._result(f"People: {len(people)} ({_short(people)}).")

    async def no_one_else(self, request: NoArgs) -> str:
        """They say no one else was involved or saw it."""
        if (err := self._visible("people")) is not None:
            return err
        if not self.answers.get("people"):
            self.answers["people_none"] = True
            self._send("intake.choose", {"field": "people", "options": ["none"]})
        self.passed.add("people")
        self._landed()
        return self._result("People: no one else.")

    async def set_anonymity(self, request: AnonymityRequest) -> str:
        """Pick how they want to be identified. For named or confidential they type
        their own name and contact on the card; never ask them to say it."""
        if (err := self._visible("anonymity")) is not None:
            return err
        self.answers["anonymity"] = request.mode
        self.passed.discard("anonymity")
        self._send("intake.anonymity", {"mode": request.mode})
        self._landed()
        extra = (
            " They type their name and contact on the card themselves; do not ask them to say it."
            if request.mode != "anonymous"
            else " Never ask for their name or contact."
        )
        return self._result(f"anonymity: {request.mode}.{extra}")

    async def go_to_step(self, request: StepRequest) -> str:
        """Open one step of the workspace (to offer the evidence upload, or to go
        back and change something)."""
        step = request.step
        if (err := self._open()) is not None:
            return err
        steps = g.visible_steps(self.track, self.answers)
        if step not in steps:
            return f"Not a step now. Steps: {', '.join(steps)}."
        self.step = step
        self._send("intake.step", {"step": step})
        self._landed("evidence" if step == "evidence" else "step")
        f = g.field(step) or {}
        return f"Opened {step}. Its question: {f.get('ask') or ''!r}."

    async def describe_evidence(self, request: EvidenceRequest) -> str:
        """Note evidence that exists but they cannot upload (it goes in the report)."""
        if (err := self._visible("evidence")) is not None:
            return err
        self.evidence_described = request.text.strip()
        self.passed.add("evidence")
        self._send(
            "intake.text",
            {"field": "evidence_note", "text": self.evidence_described, "mode": "replace"},
        )
        self._landed()
        return self._result("Evidence described; it goes in the write-up.")

    async def skip(self, request: SkipRequest) -> str:
        """They don't know or would rather not answer this step: move on. A
        required step is recorded as not known or not said."""
        step = request.step
        if (err := self._visible(step)) is not None:
            return err
        f = g.FIELDS[step]
        self.passed.add(step)
        if f.get("required") and not g.answered(step, self.answers):
            kind = f["step"]
            if step == "people":
                self.answers["people_none"] = True
                self._send("intake.choose", {"field": "people", "options": ["none"]})
            elif kind in ("choice", "multi"):
                ids = {o["id"] for o in g.options(step)}
                pick = next((x for x in ("unknown", "unsure") if x in ids), PREFER_NOT)
                self.answers[step] = [pick] if kind == "multi" else pick
                self._send("intake.choose", {"field": step, "options": [pick]})
            elif kind == "text":
                self.answers[step] = _NOT_KNOWN
                self._send("intake.text", {"field": step, "text": _NOT_KNOWN, "mode": "replace"})
            elif kind == "date":
                self.answers["when"] = {"kind": "unsure"}
                self._send("intake.when", {"kind": "unsure"})
            elif kind == "place":
                self.answers[step] = {"note": "Not said"}
                self._send("intake.where", {"field": step, "note": "Not said"})
        self._landed()
        return self._result(f"{step} skipped.")

    # ─── Tools: the end of a report ─────────────────────────────────────

    async def review(self, request: ReviewRequest) -> str:
        """Write the case up on the Review step once every required step is
        answered; it reads your short version back and asks them to press Submit.
        Say only a few words before calling it."""
        if (err := self._open()) is not None:
            return err
        if self.track not in ("ethics", "danger"):
            return "Review is for a genuine concern; a service or HR matter is closed with close_noted."
        if self.filed is not None:
            return "Already submitted."
        miss = g.missing(self.track, self.answers)
        if miss:
            say(self._said("review_missing", ask=self._ask(miss[0])))
            return f"Not ready: still required {', '.join(miss)}. You asked for {miss[0]}."
        args: dict[str, Any] = request.model_dump(exclude={"short_version"}, exclude_none=True)
        if self.evidence_described and not any("evidence" in s.lower() for s in request.triage):
            args["triage"] = [*request.triage, f"Evidence described: {self.evidence_described}"]
        self.review_sent = args
        self.step = "review"
        self._send("intake.review", args)
        say(self._said("review", short=request.short_version.strip()))
        t = g.triage(self.track, self.answers)
        return (
            f"The review is on screen. Priority {t.priority} ({'; '.join(t.reasons)}); "
            f"routing {', '.join(g.team_label(x) for x in t.routing)}. They press Submit."
        )

    async def close_noted(self, request: NotedRequest) -> str:
        """Service and HR: show the Noted card and file it for customer care or HR;
        it says the close itself. Say nothing before it beyond a few words."""
        if self.track not in ("service", "hr"):
            return "close_noted is for a service or HR matter; a genuine concern goes to review."
        if self.noted_sent is not None:
            return "Already noted."
        args = {"summary": request.summary, "order_ref": request.order_ref or None}
        if request.order_ref:
            self.answers["order_ref"] = request.order_ref
        self.noted_sent = args
        self.step = "noted"
        self._send("intake.noted", args)
        say(self._said("service_close" if self.track == "service" else "hr_close"))
        return "Noted and filed for the team. Close politely if they say anything more."

    async def end_call(self, request: NoArgs) -> str:
        """Hang up, after your goodbye in the same response, once they are done."""
        self.session.end("caller_done")
        return "ended"

    # ─── Language and reading ───────────────────────────────────────────

    async def set_language(self, request: LanguageRequest) -> str:
        """Speak and listen in another language for the rest of the call."""
        tag = self.persona.tag(request.language)
        configure_soon(self.session, self._speaking(tag))
        return f"the call is now in {self.persona.labels[tag]}"

    async def _requested(self, session: Session, tag: str) -> None:
        """The toggle: both legs in one awaited request, then a written line in the
        new language at the next quiet spell."""
        if tag == self.lang or tag not in self.persona.languages:
            return
        was = self.lang
        try:
            await session.configure(self._speaking(tag))
        except RequestRejected as rejected:
            logger.warning("ethics: switch to {} refused: {}", tag, rejected)
            self.lang = was
            self.session.dispatch(LanguageChanged(language=was))
            return
        name = self.persona.labels[tag]
        self.append_note(f"[They switched the call to {name} on the toggle; speak {name} now.]")
        self._say_soon(lambda: SAID["switched"][tag])

    def _speaking(self, tag: str) -> Config:
        """Both legs in ``tag``, and the page's toggle moved to it."""
        if tag != self.lang:
            self.session.dispatch(LanguageChanged(language=tag))
        self.lang = tag
        logger.info("ethics: language -> {}", tag)
        return Config(
            stt=SttConfig(language=self.persona.language(tag), patience=PATIENCE),
            tts=TtsConfig(voice=self.persona.voice(tag), language=self.persona.language(tag)),
        )

    @needs_result_now
    async def read_report(self, request: NoArgs) -> str:
        """Read the report as it stands: what is filled, what is still needed, the
        computed priority and routing."""
        return self.report_note()

    @property
    def tools(self) -> list[Any]:
        return [
            self.begin,
            self.set_category,
            self.choose,
            self.write,
            self.set_number,
            self.set_when,
            self.set_place,
            self.add_person,
            self.no_one_else,
            self.set_anonymity,
            self.go_to_step,
            self.describe_evidence,
            self.skip,
            self.review,
            self.close_noted,
            self.end_call,
            self.set_language,
            self.read_report,
        ]


#: "Nothing left to ask": the offer to write the report up.
SAID_ALL_DONE: dict[str, str] = {
    "en": "I have everything I need. Shall I write up your report now?",
    "hi": "मेरे पास सारी जानकारी आ गई है। क्या मैं अब आपकी report लिख दूँ?",
}

#: Live calls by session id, for a redial to rejoin (rejoin.py).
REJOIN: Rejoin[EthicsBrain] = Rejoin()

__all__ = ["REJOIN", "EthicsBrain", "LanguageChanged"]
