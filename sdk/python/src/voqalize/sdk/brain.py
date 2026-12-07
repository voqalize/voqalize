"""The Brain — callbacks in, speech and actions out.

    from voqalize.sdk import Brain, SpeechChunk, SpeechEnd, SpeechStart

    class Greeter(Brain):
        async def greet(self, session):
            return "Hi! How can I help?"

        async def on_user_message(self, session, msg):
            yield SpeechStart()
            yield SpeechChunk(f"You said: {msg.text}")
            yield SpeechEnd()

Host it from your own WebSocket route with :func:`voqalize.sdk.run_session`, or
over the Cortex relay with :func:`serve` when your process cannot accept one.

**Voqalize owns the floor; the brain spends it.** Voqalize decides when the brain may
speak, and it does that by calling one of the two speaking callbacks. There is no
``request_floor`` and no way to interrupt the user — that absence is what makes
the system predictable, and everything else here follows from it.

A speaking callback is an async generator, and **the generator is the mouth**:
``SpeechStart`` / ``SpeechChunk`` / ``SpeechEnd`` are the only things it may yield,
because speech is the only thing whose position on the audio timeline is its
meaning. Awaiting between them is fine — that is how a tool call sits between two
things you say.

Everything else is a method on the :class:`Session` handed to every callback:
``session.dispatch(action)`` to render, ``await session.configure(...)``
to switch language, ``session.end()`` to hang up. Those are floor-free, so they
read the same from inside a turn and from the five callbacks that are not
generators at all — and, called at the same point in a generator body, they reach
the wire at exactly the same point as a yield would.

``configure`` is awaited, because Voqalize answers it. Awaiting is how a language
it has no recognizer for becomes a :class:`RequestRejected` you handle, rather
than a call that runs on sounding wrong and reports nothing. It is safe to await
from anywhere a brain runs, including from inside a turn.

``cancel_speech`` is the one way a brain takes speech back. It names a unit by
the id the SDK wrote onto its ``SpeechStart``, stops it where playout has got
to, and returns that unit's :class:`Finalize` — what the user heard before the
cut. It is not a barge-in: the turn stays open, and the generator may go on to
open another unit. A guardrail that flags text already sent is what it is for.

The turn is over when the generator returns. **It does not wait for the audio to
finish playing**, which is the part that surprises people: what the user actually
heard arrives later, per speech unit, at :meth:`Brain.on_finalize`.

Mapping onto the wire:

- ``on_user_message``       ← ``UserMessageFrame``
- ``on_user_idle``          ← ``UserIdleFrame``
- ``on_rtvi``               ← ``RTVIFrame``
- ``SpeechStart``/``SpeechEnd`` → ``Speech{Start,End}Frame`` (mints one ``speech_id``)
- ``SpeechChunk``                 → ``SpeechChunkFrame``
- ``session.cancel_speech`` → ``SpeechCancelFrame``, answered by that unit's ``FinalizeFrame``
- ``on_finalize``           ← ``FinalizeFrame``
- ``session.send_rtvi``     → ``RTVIFrame``
- ``session.report_step``   → ``TurnStepFrame``, never answered
- an ``Action``             → an RTVI ``ui-command``
- ``configure_*``           → a ``Configure*Frame``, answered by one ``ResponseFrame``
- barge-in                  ← ``InterruptionFrame`` → every turn through the watermark is cancelled

Correlation never appears in this surface. Voqalize mints a ``turn_id`` for each
stimulus and the SDK binds the speech it produces to that turn, so a barge-in can
name exactly what is dead.
"""

from __future__ import annotations

import asyncio
import contextlib
import time
from collections import OrderedDict
from collections.abc import AsyncGenerator, Awaitable, Callable
from contextvars import ContextVar
from typing import Any

from loguru import logger

from ._identity import TENANT_ID_REMOVED, verified_identity
from .actions import Action
from .engine import Emitter, SessionAdapter, SessionFactory
from .events import (
    Error,
    Finalize,
    RTVIMessage,
    Speech,
    SpeechChunk,
    SpeechEnd,
    SpeechStart,
    TurnStep,
    UserIdle,
    UserMessage,
)
from .outbound import CortexAgent
from .wire import (
    WIRE_VERSION,
    Capability,
    Config,
    ConfigureFrame,
    ConfigureRequest,
    EndFrame,
    ErrorCode,
    ErrorFrame,
    FinalizeFrame,
    Frame,
    InterruptionFrame,
    Language,
    ResponseFrame,
    RTVIFrame,
    RTVIType,
    SessionStartFrame,
    SpeechCancelFrame,
    SpeechChunkFrame,
    SpeechEndFrame,
    SpeechStartFrame,
    TurnStepFrame,
    UserIdleFrame,
    UserMessageFrame,
)
from .wire.frames import RTVI_TO_APP

__all__ = [
    "Brain",
    "RequestRejected",
    "Session",
    "Unsupported",
    "WireError",
    "serve",
]

# The turn a brain callback is running for, so floor-free calls made from inside
# one can annotate what they send without the brain threading it through.
_current_turn: ContextVar[int | None] = ContextVar("voqalize_turn", default=None)

#: How long a `session.configure_*` call waits for Voqalize's answer. Comfortably
#: past Voqalize's own wait on the recognizer, so a rejection in flight
#: arrives as a rejection rather than as a timeout. `session.cancel_speech`
#: waits the same bound for its unit's Finalize.
REQUEST_TIMEOUT_S = 10.0

# How many recent turns a session remembers the start of, to place their steps.
_TURNS_REMEMBERED = 32

#: How many settled units `session.cancel_speech` still answers from memory. A
#: guardrail's verdict on a unit lands seconds after it, not minutes, so this is
#: the recent past; an id older than it raises rather than wait for a Finalize
#: that already came.
_SETTLED_KEPT = 64


class WireError(RuntimeError):
    """A brain broke one of its four obligations:

    1. **Balanced brackets.** Every ``SpeechStart`` is followed by a
       ``SpeechEnd``, or cancelled with ``session.cancel_speech``; a
       ``SpeechChunk`` outside a unit is a wire error.
    2. **You don't block.** A callback that stalls holds the floor open and the
       user hears nothing.
    3. **You don't speak outside a speaking callback.**
    4. **``greet`` is fast.** It runs before the user has heard anything.

    Almost always the first: an unbalanced bracket, or speech yielded from a
    callback that holds no floor.
    """


class RequestRejected(RuntimeError):
    """Voqalize refused a ``session.configure`` call and applied none of it.

    A request is accepted or rejected whole, so on this exception the previous
    setting is still in force and the call is still coherent — an unsupported
    language leaves both legs where they were rather than moving one of them.
    ``detail`` is Voqalize's own reason, written to be shown.

    ``code`` is the same reason by kind, for a brain to act on without reading
    ``detail``: :attr:`ErrorCode.UNSUPPORTED_VOICE` or
    :attr:`ErrorCode.UNSUPPORTED_LANGUAGE` when the voice or the language is
    why, :attr:`ErrorCode.INVALID_REQUEST` for anything else in the request.
    It is ``None`` from a Voqalize that does not say, and
    :attr:`ErrorCode.UNKNOWN` for a kind this SDK does not know yet.
    """

    def __init__(self, op: str, detail: str, code: ErrorCode | None = None) -> None:
        super().__init__(f"{op} rejected: {detail}")
        self.op = op
        self.detail = detail
        self.code = code


class Unsupported(RuntimeError):
    """The Voqalize serving this session does not honour the call you made.

    Raised before anything is sent. Voqalize says what it honours beyond the
    wire version's baseline when the session opens, and a frame it did not list
    would be skipped rather than refused — so the SDK refuses here, where the
    difference is still visible. Check first with the matching ``session.can_*``
    property; ``capability`` names what was missing.
    """

    def __init__(self, op: str, capability: Capability) -> None:
        super().__init__(
            f"{op}: the Voqalize serving this session does not support it "
            f"(it did not advertise {capability.value!r}). Check the matching "
            f"session.can_* property before calling."
        )
        self.op = op
        self.capability = capability


def _names_a_string(config: Config) -> bool:
    """Whether ``config`` names a voice by its id, or a language as a plain
    string rather than as a :class:`Language` member, which only a Voqalize
    advertising :attr:`Capability.STRING_CONFIG` reads. A voice always goes
    out as its id, :class:`Voice` member or not."""
    named: list[object] = []
    if config.tts is not None:
        named += [config.tts.voice, config.tts.language]
    if config.stt is not None:
        # The primary language goes out in the same field as stt.language.
        named += [config.stt.language, *config.stt.languages[:1]]
    return any(value is not None and not isinstance(value, Language) for value in named)


def _names_an_stt_model(config: Config) -> bool:
    """Whether ``config`` sets a field only a Voqalize advertising
    :attr:`Capability.STT_MODEL` reads; one that predates it would skip them
    and answer accepted, still listening in one language."""
    return config.stt is not None and (
        config.stt.model is not None or len(config.stt.languages) > 1
    )


# ─── The session ──────────────────────────────────────────────────────────────


class Session:
    """The capability handle: it emits to the wire, and it owns the in-flight
    machinery whose lifetime is exactly the socket.

    That rule is what keeps it thin. In-flight request ids die when the socket
    dies, so they live here. Conversation history, model context and domain state
    have a different lifetime — they may outlive the session — and belong to the
    brain.
    """

    def __init__(
        self,
        adapter: _BrainAdapter,
        session_id: str,
        init: dict[str, Any],
        capabilities: frozenset[Capability] = frozenset(),
    ) -> None:
        self._adapter = adapter
        #: The session id Voqalize assigned.
        self.id = session_id
        #: The opaque init data Voqalize was handed at connect. Read your own keys
        #: out of it — the SDK never interprets it.
        self.init = init
        #: What this Voqalize honours beyond the wire version's baseline, as it
        #: said when the session opened. Read the ``can_*`` properties rather
        #: than this set.
        self.capabilities = capabilities
        identity = verified_identity.get()
        #: The agent this session was signed for, from the connection's
        #: verified token: the call's identity (an agent belongs to exactly one
        #: account, which the SDK does not expose). ``None`` when nothing
        #: verified one: a brain behind the Cortex relay (the relay already
        #: admits only your agent's sessions) or a
        #: ``run_session(..., allow_unverified=True)`` in local development.
        #: Branch on it when one brain serves several agents; to refuse every
        #: other agent, pass ``expect_agent=`` to ``run_session``.
        self.agent_id: str | None = identity.agent_id if identity else None
        # One id per speech unit, session-monotonic. Voqalize never reads it — it
        # comes back on the Finalize naming the unit it belongs to, and nothing
        # on that side compares, orders or formats it.
        self._speech_seq = 0
        # One id per configure request, session-monotonic. Its whole job is to
        # name the answer that comes back.
        self._request_seq = 0
        self._awaiting: dict[int, asyncio.Future[ResponseFrame]] = {}
        self._ended = False
        # Units opened and not yet finalized; the recently finalized, by id, so a
        # cancel that lost the race to playout still has an answer; the units
        # this end cancelled, whose later frames the adapter drops; and whoever
        # is blocked on a cancelled unit's Finalize.
        self._open: set[int] = set()
        self._settled: OrderedDict[int, Finalize] = OrderedDict()
        self._cancelled: set[int] = set()
        # Cancelled units whose SpeechEnd the generator already yielded and the
        # adapter held back. Sent after all if the cancel goes unanswered.
        self._end_withheld: set[int] = set()
        self._finals: dict[int, asyncio.Future[Finalize]] = {}
        # When each recent turn's stimulus arrived, on the monotonic clock.
        self._turn_began: OrderedDict[int, float] = OrderedDict()

    def __getattr__(self, name: str) -> Any:
        # Only reached for a name the session does not have: point the one
        # removed attribute a 0.15 brain may still read at its replacement.
        if name == "tenant_id":
            raise AttributeError(f"Session.tenant_id {TENANT_ID_REMOVED}")
        raise AttributeError(f"{type(self).__name__!r} object has no attribute {name!r}")

    # ─── The app ────────────────────────────────────────────────────────

    def send_rtvi(self, type: RTVIType, data: Any = None, *, id: str | None = None) -> None:
        """Send one RTVI message to the app. Never blocks.

        Callable from anywhere — inside a turn, from work that finished long
        after the turn that started it — because a message carries no audio and so
        needs no floor. Inside a turn it hits the wire in
        the order it runs, so it cannot jump ahead of speech you already yielded,
        and it is annotated with that turn for traces.

        Quote ``id`` back from the message you are answering when RTVI gave it
        one. Only the five types in
        :data:`~voqalize.sdk.wire.frames.RTVI_TO_APP` may be sent; the app
        originates the rest, and Voqalize refuses one arriving from a brain.
        """
        if type not in RTVI_TO_APP:
            raise WireError(
                f"a brain may not send RTVI {type.value!r}: the app originates it. "
                f"Sendable types are {sorted(t.value for t in RTVI_TO_APP)}."
            )
        self._adapter.emit(RTVIFrame(type=type, data=data, id=id, turn_id=_current_turn.get()))

    def dispatch(self, action: Action) -> None:
        """Send an action to the app. Never blocks, and nothing comes back.

        Sugar over :meth:`send_rtvi`: it rides RTVI's own ``ui-command``, which a
        pipecat client reads with ``useUICommandHandler`` and no adapter of ours.
        An answer is an ordinary ``client-message`` arriving at
        :meth:`Brain.on_rtvi`, correlated by whatever your app puts in it.
        """
        self.send_rtvi(
            RTVIType.UI_COMMAND,
            {"command": type(action).__voqal_action__, "payload": action.to_payload()},
        )

    def _discard_pending(self) -> None:
        for future in self._awaiting.values():
            future.cancel()
        self._awaiting.clear()
        for final in self._finals.values():
            final.cancel()
        self._finals.clear()

    # ─── Ending the call ────────────────────────────────────────────────

    def end(self, reason: str = "agent_ended") -> None:
        """Hang up. Callable from anywhere — every callback is handed the session.

        To say goodbye first, speak it and then call this: the generator body
        resumes only after the SDK has consumed everything you yielded, so
        writing it in that order *is* the ordering, and the goodbye is heard.
        Voqalize ends on a *control* frame — delivered in order, TTS finishing the
        contexts already open and the transport playing out its audio queue
        before either stops — so nothing already spoken is cut off. To abandon a
        call instead, call this without speaking first. Idempotent. ``reason`` is
        logged locally; Voqalize never needs the brain's rationale to hang up, so it
        does not cross the wire.
        """
        if self._ended:
            return
        self._ended = True
        logger.info("session {}: ending (reason={})", self.id, reason)
        self._adapter.emit(EndFrame())

    # ─── Configuration ──────────────────────────────────────────────────
    #
    # Every one of these is a request, and every request is answered. Awaiting
    # the answer is how a setting Voqalize cannot honour becomes an exception here
    # instead of a call that sounds wrong and reports nothing.
    #
    # Accepted means Voqalize took the change, not that you can hear it yet: each
    # method says below where its boundary is.

    async def configure(self, config: Config) -> None:
        """Override the session's configuration. Brain → Voqalize.

        The session opened on the configuration supplied to ``sessions.connect``,
        resolved over Voqalize's defaults. The brain may change it from
        ``on_session_start`` or later — the user switched language, the line
        got noisy, this one needs longer to think. By the time the brain runs,
        the pipeline is already built::

            await session.configure(
                Config(
                    stt=SttConfig(language=Language.TA),
                    tts=TtsConfig(language=Language.TA, voice="aurivox-1/meera"),
                )
            )

        Both language legs, always — :class:`Config` refuses to be built with one
        and not the other, because half a language change is silent. They may
        differ: a voice speaks fewer languages than the recognizer hears, so a
        call heard in Assamese is spoken with the Hindi clip, said out loud rather
        than substituted behind your back. Which voice speaks what is in the
        catalog.

        Where each change lands:

        - **tts** — the next speech unit. The synthesizer locks the voice for one
          synthesis context and Voqalize pins one context per unit, so the
          sentence being spoken finishes in the old voice.
        - **stt.language** — once the open turn commits. The recognizer carries
          per-turn decoder state, so the turn being spoken still transcribes as
          spoken.
        - **stt.model** and **stt.languages** — once the open turn
          commits, like ``stt.language``.
        - **stt.patience** — at once, including the pause already running. It
          bounds a silence counter that resets at every word, so there is no
          decoder state for it to disturb.
        - **idle** — immediately. Voqalize owns that timer, and one already
          running restarts on the new duration before the answer comes back.
        - **redial** — immediately, and for the rest of the call. Turn it on
          only if this brain can pick the call up again on a new socket; see
          :class:`RedialConfig`.
        - **late** — from the next turn. Voqalize's line when a turn goes long
          without audio: off, later, or in your own words; see
          :class:`LateConfig`.

        Accepted means Voqalize took the change, not that you can hear it yet.
        Rejection is all-or-nothing and raises :class:`RequestRejected` with the
        reason and its ``code``: nothing in the request applied, and the call is
        still wholly in the state it was in.

        A voice or language named as a string rather than a catalog member
        needs :attr:`can_configure_strings`. Without it, this raises
        :class:`Unsupported` before sending anything: a Voqalize that predates
        the string fields would skip them and answer accepted. Turning redial
        on needs :attr:`can_redial`, any ``late`` needs :attr:`can_late`, and
        an ``stt.model`` or more than one of ``stt.languages`` needs
        :attr:`can_choose_stt_model`, for the same reason.
        """
        if not self.can_configure_strings and _names_a_string(config):
            raise Unsupported("configure", Capability.STRING_CONFIG)
        if not self.can_redial and config.redial is not None and config.redial.enabled:
            raise Unsupported("configure", Capability.REDIAL)
        if not self.can_late and config.late is not None:
            raise Unsupported("configure", Capability.LATE)
        if not self.can_choose_stt_model and _names_an_stt_model(config):
            raise Unsupported("configure", Capability.STT_MODEL)
        await self._request("configure", ConfigureFrame(config=config))

    @property
    def can_configure_strings(self) -> bool:
        """Whether this Voqalize reads a voice or language given as a string —
        ``"aurivox-1/ananya"``, ``"en-IN"`` — in :meth:`configure`. A member of
        the :class:`Voice` and :class:`Language` catalogs works either way.
        Fixed for the session's life."""
        return Capability.STRING_CONFIG in self.capabilities

    @property
    def can_redial(self) -> bool:
        """Whether this Voqalize honours ``Config(redial=RedialConfig(enabled=True))``:
        when this brain's socket drops without a hang-up, it dials the brain
        again for the same session instead of ending the call. Fixed for the
        session's life."""
        return Capability.REDIAL in self.capabilities

    @property
    def can_late(self) -> bool:
        """Whether this Voqalize honours ``Config(late=LateConfig(...))``: its
        line when a turn goes long without audio can be turned off, delayed or
        put in your own words. Fixed for the session's life."""
        return Capability.LATE in self.capabilities

    @property
    def can_choose_stt_model(self) -> bool:
        """Whether this Voqalize reads ``SttConfig(model=..., languages=...)``
        — a multilingual recognizer such as ``"audira-multi"`` — and says which
        language each turn was heard in on :attr:`UserMessage.language`. Fixed
        for the session's life."""
        return Capability.STT_MODEL in self.capabilities

    async def _request(self, op: str, frame: ConfigureRequest) -> None:
        """Send one request and block on its answer.

        Safe from anywhere a brain runs — Voqalize's answer bypasses the frame lanes
        entirely, so awaiting one inside a callback cannot stall the delivery of
        the answer it is waiting for.
        """
        self._request_seq += 1
        frame.request_id = self._request_seq
        future: asyncio.Future[ResponseFrame] = asyncio.get_running_loop().create_future()
        self._awaiting[frame.request_id] = future
        self._adapter.emit(frame)
        try:
            response = await asyncio.wait_for(future, REQUEST_TIMEOUT_S)
        except TimeoutError:
            raise TimeoutError(
                f"{op}: Voqalize did not answer within {REQUEST_TIMEOUT_S:g}s, so whether "
                f"it applied is unknown"
            ) from None
        finally:
            self._awaiting.pop(frame.request_id, None)
        if not response.accepted:
            raise RequestRejected(op, response.detail, response.code)

    def _settle_request(self, frame: ResponseFrame) -> None:
        future = self._awaiting.pop(frame.request_id, None)
        if future is None:
            logger.warning(
                "session {}: answer to request {} arrived with nobody waiting",
                self.id,
                frame.request_id,
            )
            return
        if not future.done():
            future.set_result(frame)

    # ─── What a turn did ────────────────────────────────────────────────

    @property
    def can_report_steps(self) -> bool:
        """Whether this Voqalize records :meth:`report_step`. Fixed for the
        session's life — it is what Voqalize said when the session opened."""
        return Capability.TURN_STEPS in self.capabilities

    def report_step(self, step: TurnStep, *, turn_id: int | None = None) -> None:
        """Tell Voqalize about one piece of work the brain did for a turn — a
        model request, a tool, a database query, an API or MCP call. Never
        blocks, and nothing comes back.

        Voqalize keeps it in the call record beside the turn, so where a slow or
        expensive turn spent its time and tokens can be read from the call, for
        any model, without the brain's logs. The voice brains in this SDK
        (:class:`~voqalize.sdk.voice.VoiceCore` and its subclasses) report every
        model request and every tool unless built with ``report_steps=False``; a
        brain reports anything else of its own with this, when the work ends::

            started = time.monotonic()
            rows = await db.fetch(query)
            session.report_step(
                TurnStep(
                    kind="database",
                    name="orders",
                    duration_ms=round((time.monotonic() - started) * 1000),
                    counts={"rows": len(rows)},
                )
            )

        Facts about the work only — no prompt, no arguments, no result, no
        prices. ``turn_id`` defaults to the turn the call is made from, which is
        right inside a speaking callback, including in its ``finally``. A step
        whose ``start_ms`` is ``None`` began ``duration_ms`` before now.

        - Raises :class:`Unsupported` before sending anything when
          :attr:`can_report_steps` is false.
        - Raises ``ValueError`` outside a turn with no ``turn_id`` given, and for
          a step with no ``start_ms`` on a turn this session no longer remembers
          the start of.
        """
        if not self.can_report_steps:
            raise Unsupported("report_step", Capability.TURN_STEPS)
        turn = _current_turn.get() if turn_id is None else turn_id
        if turn is None:
            raise ValueError(
                "report_step was called outside a turn without a turn_id; pass the "
                "turn the step belongs to."
            )
        start_ms = step.start_ms
        if start_ms is None:
            began = self._turn_began.get(turn)
            if began is None:
                raise ValueError(
                    f"report_step: turn {turn} began too long ago to place the step; "
                    "give its start_ms."
                )
            start_ms = max(0, round((time.monotonic() - began) * 1000) - step.duration_ms)
        self._adapter.emit(
            TurnStepFrame(
                turn_id=turn,
                kind=step.kind,
                name=step.name,
                provider=step.provider,
                start_ms=start_ms,
                duration_ms=step.duration_ms,
                first_output_ms=step.first_output_ms,
                counts=dict(step.counts),
            )
        )

    def _began_turn(self, turn_id: int) -> None:
        """Remember when the stimulus that opened ``turn_id`` arrived, which is
        where its steps' times run from. Only the newest few: a step is reported
        as its work ends, inside the turn or just after it."""
        self._turn_began[turn_id] = time.monotonic()
        while len(self._turn_began) > _TURNS_REMEMBERED:
            self._turn_began.popitem(last=False)

    # ─── Taking speech back ─────────────────────────────────────────────

    @property
    def can_cancel_speech(self) -> bool:
        """Whether this Voqalize honours :meth:`cancel_speech`. Fixed for the
        session's life — it is what Voqalize said when the session opened."""
        return Capability.SPEECH_CANCEL in self.capabilities

    async def cancel_speech(self, speech_id: int | None) -> Finalize:
        """Stop one speech unit now, and return what the user heard of it.

        Name the unit by the id the SDK wrote onto its ``SpeechStart``::

            async def on_user_message(self, session, msg):
                start = SpeechStart()
                yield start
                async for piece in self.llm.stream(msg.text):
                    if self.guardrail.flags(piece):
                        fin = await session.cancel_speech(start.speech_id)
                        self.history.append(fin.heard)   # what was actually said
                        break
                    yield SpeechChunk(piece)
                else:
                    yield SpeechEnd()

        Voqalize drops whatever of the unit has not played and answers with the
        unit's :class:`Finalize` — the one it owes every unit, so there is no
        second answer and no acknowledgement. ``fin.heard`` is a verbatim prefix
        of ``fin.generated``, accurate to about a word either way; audio already
        on its way to the user cannot be recalled, so a cautious reading is that
        they may have heard one word more. :meth:`Brain.on_finalize` still fires
        for the unit, as it does for every unit.

        **The turn stays open.** This is not a barge-in: no other turn is cut and
        the generator may go on to open a new unit on the same turn. A cancelled
        unit needs no ``SpeechEnd``, and any ``SpeechChunk`` or ``SpeechEnd`` the
        generator yields for it afterwards is dropped here, so stopping your own
        model is the only thing left to do. Today the cut stops every unit still
        playing or queued, not just this one — including a later unit still
        streaming, whose remaining yields are dropped the same way; each gets its
        own truthful :class:`Finalize`.

        - A unit that already finished returns its :class:`Finalize` at once, and
          sends nothing. So does a second cancel of the same unit.
        - Raises :class:`Unsupported` before sending anything when
          :attr:`can_cancel_speech` is false.
        - Raises ``ValueError`` for an id this session never opened, or ``None``
          — a ``SpeechStart`` the SDK has not consumed yet has no id.
        - Raises ``TimeoutError`` if the Finalize has not arrived within
          ``REQUEST_TIMEOUT_S``. The unit then counts as still open: a
          ``SpeechEnd`` the generator already yielded is sent now, and otherwise
          close it with ``SpeechEnd`` as usual.

        Safe from a turn and from ``on_rtvi`` or a task of your own. Not from
        :meth:`Brain.on_finalize` or :meth:`Brain.on_error` for a *different*
        unit: those run in line with incoming frames, so the Finalize this waits
        for queues behind the callback that is waiting for it.
        """
        if not self.can_cancel_speech:
            raise Unsupported("cancel_speech", Capability.SPEECH_CANCEL)
        if speech_id is None:
            raise ValueError(
                "cancel_speech: this SpeechStart has no speech_id yet. The SDK writes "
                "it when it consumes the yield, so cancel after `yield start`."
            )
        settled = self._settled.get(speech_id)
        if settled is not None:
            return settled
        if speech_id not in self._open:
            if 0 < speech_id <= self._speech_seq:
                raise ValueError(
                    f"cancel_speech: speech {speech_id} finalized more than "
                    f"{_SETTLED_KEPT} units ago, and its Finalize went to on_finalize"
                )
            raise ValueError(f"cancel_speech: speech {speech_id} was never opened by this session")
        final = self._finals.get(speech_id)
        if final is None:
            final = asyncio.get_running_loop().create_future()
            self._finals[speech_id] = final
        if speech_id not in self._cancelled:
            self._cancelled.add(speech_id)
            self._adapter.emit(SpeechCancelFrame(speech_id=speech_id))
        try:
            # Shielded, because two callers may wait on one unit and a timeout in
            # one of them must not cancel the answer for the other.
            return await asyncio.wait_for(asyncio.shield(final), REQUEST_TIMEOUT_S)
        except TimeoutError:
            # Unanswered, so not evidently closed: stop suppressing the unit, and
            # its SpeechEnd — the generator's, or the one a finished turn sends —
            # still goes out to close it.
            self._cancelled.discard(speech_id)
            if speech_id in self._end_withheld:
                self._end_withheld.discard(speech_id)
                self._adapter.emit(SpeechEndFrame(speech_id=speech_id))
            raise TimeoutError(
                f"cancel_speech: Voqalize did not finalize speech {speech_id} within "
                f"{REQUEST_TIMEOUT_S:g}s"
            ) from None

    # ─── Internal ───────────────────────────────────────────────────────

    def _next_speech_id(self) -> int:
        self._speech_seq += 1
        self._open.add(self._speech_seq)
        return self._speech_seq

    def _is_closed(self, speech_id: int) -> bool:
        """Whether nothing more of this unit may go on the wire: cancelled, or
        already finalized while it was still open."""
        return speech_id in self._cancelled or speech_id not in self._open

    def _withhold_end(self, speech_id: int) -> None:
        """The generator closed a unit whose cancel is still unanswered."""
        if speech_id in self._cancelled and speech_id in self._open:
            self._end_withheld.add(speech_id)

    def _settle_unit(self, fin: Finalize) -> None:
        """Record a unit's one Finalize, and wake whoever cancelled it."""
        self._open.discard(fin.speech_id)
        self._end_withheld.discard(fin.speech_id)
        self._settled[fin.speech_id] = fin
        while len(self._settled) > _SETTLED_KEPT:
            self._settled.popitem(last=False)
        final = self._finals.pop(fin.speech_id, None)
        if final is not None and not final.done():
            final.set_result(fin)


# ─── The Brain contract ───────────────────────────────────────────────────────


class Brain:
    """Subclass this. Your object holds only your state; capability arrives as the
    ``session`` passed into every callback.

    Only :meth:`on_user_message` is required.

    **Voice and language are a call to :meth:`Session.configure` from
    :meth:`on_session_start`**, which runs before the greeting::

        from voqalize.sdk.wire import Config, Language, SttConfig, TtsConfig

        class ConciergeBrain(Brain):
            async def on_session_start(self, session: Session) -> None:
                await session.configure(
                    Config(
                        stt=SttConfig(language=Language.HI),
                        tts=TtsConfig(language=Language.HI, voice="aurivox-1/ananya"),
                    )
                )

    A hook, not a class attribute, because the language is often *this* call's:
    the user's own, or the connecting page's, neither of which a value fixed at
    import time can name. A brain that has no such choice to make writes the
    constant here and pays nothing for it.

    A page that settles the language before the call exists sends it with the
    connect request instead, and this brain configures nothing — one answer, one
    authority.
    """

    # Set by the adapter the moment the session exists — before
    # `on_session_start`, before anything a subclass can override. A class-level
    # default so a subclass that defines `__init__` without calling super still
    # has it.
    _session: Session | None = None

    @property
    def session(self) -> Session:
        """The session this brain serves, reachable from anywhere on the instance.

        Every hook is also *handed* the session, and inside a hook that parameter
        is the one to use — it is the same object, and it cannot be unset. This
        property exists for the code that cannot be handed anything: a tool's
        signature is the schema Gemini is given, so a `session` parameter would be
        something the model tries to fill. Tools read `self.session`; hooks take
        the parameter. The line between them is whether we call it or the model does.
        """
        if self._session is None:
            raise RuntimeError(
                f"{type(self).__name__}.session was read before the session started. "
                "It is set by the SDK when Voqalize opens the call, so it is available "
                "in every hook and every tool — but not in __init__."
            )
        return self._session

    # ─── Lifecycle ──────────────────────────────────────────────────────

    async def on_session_start(self, session: Session) -> None:
        """Setup. Runs before :meth:`greet`, which is what makes a
        :meth:`Session.configure` call here land before the first word is
        spoken — that ordering is the contract, not an accident.

        This is also where a logical conversation spanning several sockets picks
        up: read your own identifier out of ``session.init`` and load your own
        history. The SDK persists nothing and interprets no identifier, so the
        context never leaves your environment.

        With redial on, it runs again on each new socket of the same call, with
        the same ``session.id`` and ``session.init``: load what you stored for
        the call here. The greeting a redialled brain returns is not spoken.
        """

    async def on_session_end(self, session: Session) -> None:
        """Teardown, as the socket closes, for any reason. Best-effort:
        exceptions are swallowed and it never blocks the socket from closing.

        It runs at least once per socket, not exactly once per call: with redial
        on, a call that moved to a new socket runs it on each, so make what it
        does idempotent (key a write on ``session.id``). And it cannot run when
        the process is killed outright, so it is no place for the only copy of
        anything."""

    async def on_error(self, session: Session, error: Error) -> None:
        """A signal from Voqalize — today, that the wire dropped data under
        congestion. The session is never killed by it. Default: ignore."""

    # ─── The opening line ───────────────────────────────────────────────

    async def greet(self, session: Session) -> str | None:
        """The first thing the agent says, as one line. Return ``None`` (the
        default) to open silently, which is right for an agent that waits to be
        addressed.

        **No model call belongs here.** A fixed line, or at most a template over
        ``session.init`` — ``f"Hi {name}, how can I help?"`` — and nothing else.
        It is ``async`` so you can look up that name, not so you can generate the
        sentence: this is the one moment where the user is sitting on a
        connected session hearing nothing, and a round-trip here is the single
        most expensive latency in the product.
        """
        return None

    # ─── The three triggers ─────────────────────────────────────────────

    def on_user_message(self, session: Session, msg: UserMessage) -> AsyncGenerator[Speech, None]:
        """The human finished speaking, so the floor is yours. Yield speech;
        return when you are done::

            async def on_user_message(self, session, msg):
                rows = await self.catalog.search(msg.text)
                session.dispatch(ShowResults(rows=rows))

                yield SpeechStart()
                yield SpeechChunk(f"I found {len(rows)}.")
                yield SpeechEnd()

        **The generator is the mouth.** Only speech is yieldable, because only
        speech has a position on the audio timeline. Everything else — an action,
        a language switch, hanging up — is a method on ``session``, callable from
        here and from the five callbacks that are not generators at all.
        """
        raise NotImplementedError("Brain.on_user_message must be implemented")

    def on_user_idle(self, session: Session, idle: UserIdle) -> AsyncGenerator[Speech, None]:
        """The human went quiet past the idle timeout and the floor is yours if
        you want it. ``idle.level`` counts escalations, so you can nudge gently at
        1 and wrap up at 3. Default: say nothing and let the silence ride."""
        return _nothing()

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        """The app said something — a tap, a keystroke, a question::

            EVENTS = AppEvents[QuantitySet | RowRemoved | CatalogSearched](
                QuantitySet, RowRemoved, CatalogSearched
            )

            async def on_rtvi(self, session, msg):
                match EVENTS.parse(msg):
                    case QuantitySet() as e:
                        self.cart[e.item_id] = e.quantity
                    case RowRemoved() as e:
                        del self.cart[e.item_id]
                    case CatalogSearched() as e:
                        session.dispatch(ShowSearchResults(rows=self.search(e.query)))

        **One envelope.** A gesture that asks — a search box, a "show me the
        alternatives" control — is still one typed event; what makes it different is
        only that you answer it with a :class:`~voqalize.sdk.actions.Action` instead
        of moving your model. Reaching past ``parse`` for a raw ``client-message``
        buys an untyped dict and a second shape to keep in your head. Type the union
        rather than the base class and this ``match`` is checked for exhaustiveness,
        so a gesture you add and forget to handle is an error, not a silent drop.

        **Name what changed; never push the whole screen.** An
        :class:`~voqalize.sdk.app_events.AppEvent` is one act, typed and addressed
        — ``li3 quantity set to 5`` — which the model can read as a sentence and
        this side can apply without diffing. A periodic whole-state push is the
        shape to avoid: nothing in it names a change, so every change has to be
        inferred, and it fills the model's context with copies of itself.

        Not a generator, which is the whole point: a click can update the screen
        or end the call, but it cannot make the agent start talking over the
        person clicking. There is nothing to yield here, so that rule needs no
        runtime check and cannot be broken. To speak to the app, call
        :meth:`Session.send_rtvi`.
        """

    # ─── What landed ────────────────────────────────────────────────────

    async def on_finalize(self, session: Session, fin: Finalize) -> None:
        """One speech unit finished playing, and this is what the user *heard* —
        the delivered prefix, not what you generated.

        Fires exactly once per unit you opened, after the callback that produced
        it has long returned — including for a unit that turned out silent, which
        reports nothing heard, because an absent report and a late one are the
        same thing to whoever is waiting for it. Record ``fin.heard``: a barged-in
        reply that generated three sentences and delivered one must go into
        history as one, or the model will reference things it never finished
        saying — a failure that is silent, cumulative, and invisible in every
        metric.

        ``fin.generated`` is what you sent, kept by the SDK, so ``fin.interrupted``
        is the two of them differing rather than a flag you have to trust.

        A unit you stopped with :meth:`Session.cancel_speech` is reported here
        too, with the same :class:`Finalize` that call returned.
        """


# ─── The adapter: wire frames ↔ Brain callbacks ───────────────────────────────


class _BrainAdapter:
    """One per session. Translates inbound envelopes into ``Brain`` callbacks and
    drives what the brain yields back onto the wire."""

    def __init__(self, brain: Brain, emitter: Emitter) -> None:
        self._brain = brain
        self._emitter = emitter
        self._session: Session | None = None
        # Speech-capable work, by the turn it answers; a barge-in cancels every
        # turn through the watermark.
        self._turns: dict[asyncio.Task[None], int] = {}
        self._watermark = 0
        # Floor-free work — app messages, result callbacks — which a barge-in has
        # no reason to touch. Cancelled only at teardown.
        self._ambient: set[asyncio.Task[Any]] = set()
        # What each open unit has put on the wire, so `Finalize` can hand the
        # brain both halves of the comparison. Voqalize promises exactly one
        # finalize per bracket a brain opened, so an entry is popped, not left.
        self._generated: dict[int, str] = {}

    # ─── Adapter services used by Session ───────────────────────────────

    def emit(self, frame: Frame) -> None:
        self._emitter.send(frame)

    def settle_response(self, frame: ResponseFrame) -> None:
        """Hand Voqalize's answer to whoever is blocked on it.

        Called straight off the reader rather than through the feeder, so it must
        stay synchronous and never block — see :mod:`.engine`.
        """
        if self._session is not None:
            self._session._settle_request(frame)

    def spawn(self, coro: Any) -> asyncio.Task[Any]:
        task = asyncio.ensure_future(coro)
        self._ambient.add(task)
        task.add_done_callback(self._ambient.discard)
        return task

    # ─── Inbound ────────────────────────────────────────────────────────

    async def handle_frame(self, frame: Frame) -> None:
        if isinstance(frame, SessionStartFrame):
            await self._start(frame)
            return

        session = self._session
        if session is None:
            return

        if isinstance(frame, UserMessageFrame | UserIdleFrame):
            # Where the turn's steps are timed from: the stimulus arriving.
            session._began_turn(frame.turn_id)

        if isinstance(frame, UserMessageFrame):
            self._spawn_turn(
                session,
                frame.turn_id,
                _speech(
                    self._brain.on_user_message(session, UserMessage(frame.text, frame.language))
                ),
            )
        elif isinstance(frame, UserIdleFrame):
            self._spawn_turn(
                session,
                frame.turn_id,
                _speech(self._brain.on_user_idle(session, UserIdle(frame.level, frame.idle_ms))),
            )
        elif isinstance(frame, InterruptionFrame):
            await self._raise_watermark(frame.through_turn)
        elif isinstance(frame, FinalizeFrame):
            fin = Finalize(
                speech_id=frame.speech_id,
                heard=frame.heard_text,
                generated=self._generated.pop(frame.speech_id, ""),
            )
            # Settled before the hook runs, so a cancel of this very unit from
            # inside on_finalize answers from memory instead of waiting on itself.
            session._settle_unit(fin)
            await self._brain.on_finalize(session, fin)
        elif isinstance(frame, RTVIFrame):
            self._deliver_rtvi(session, frame)
        elif isinstance(frame, ErrorFrame):
            await self._brain.on_error(
                session, Error(code=frame.code, message=frame.message, fatal=frame.fatal)
            )

        # Anything else (End / Cancel / …) is a lifecycle frame the runner acts
        # on; the brain has no handler for it.

    async def close(self) -> None:
        await self._cancel_turns()
        for task in list(self._ambient):
            if not task.done():
                task.cancel()
                with contextlib.suppress(asyncio.CancelledError, Exception):
                    await task
        if self._session is not None:
            self._session._discard_pending()
            with contextlib.suppress(Exception):
                await self._brain.on_session_end(self._session)

    # ─── Session start, then the opening line ───────────────────────────

    async def _start(self, frame: SessionStartFrame) -> None:
        session = Session(self, frame.session_id, dict(frame.init), frame.capabilities)
        self._session = session
        self._brain._session = session
        session._began_turn(frame.turn_id)
        if frame.wire_version != WIRE_VERSION:
            self._refuse_version(session, frame.wire_version)
            return
        try:
            await self._brain.on_session_start(session)
        except Exception as exc:
            self._abort(session, "on_session_start", exc)
            return
        try:
            opening = await self._brain.greet(session)
        except Exception as exc:
            self._abort(session, "greet", exc)
            return
        if opening:
            # A turn like any other: `SessionStart` is turn 1, and a user who
            # talks over the greeting interrupts it through that turn.
            self._spawn_turn(session, frame.turn_id, _one_unit(opening))

    def _refuse_version(self, session: Session, spoken: int) -> None:
        """Refuse a session whose wire version is not this SDK's.

        Voqalize speaks first, so this is the last moment either end can refuse
        before a call is running, and it is the only one where refusing costs
        nothing: no audio has been synthesized and the user has heard nothing.
        A version that differs in either direction means the two ends do not
        agree on what the bytes mean, and guessing is the thing a version exists
        to prevent.
        """
        logger.error(
            "brain: refusing session {} — Voqalize speaks wire {}, this SDK speaks {}",
            session.id,
            spoken,
            WIRE_VERSION,
        )
        self.emit(
            ErrorFrame(
                code=ErrorCode.WIRE_VERSION,
                message=(
                    f"wire version mismatch: Voqalize speaks {spoken}, this SDK speaks {WIRE_VERSION}"
                ),
                fatal=True,
            )
        )
        session.end(reason="wire_version_mismatch")

    def _abort(self, session: Session, hook: str, exc: Exception) -> None:
        """Fail a session that could not be opened, rather than run it broken.

        The two ways to open a session fail differently and both end here. A
        greeting spoken over state that was never built promises a working agent
        the user then talks to; a session whose greeting never arrives is dead
        air on the one turn nothing will retry. Neither is a state to keep a call
        alive in, and both are invisible to every check we have — the context
        is empty and no error surfaces. So the failure goes on the wire, fatal,
        naming the hook that raised.
        """
        logger.exception("brain: {} failed for session {}", hook, session.id)
        self.emit(ErrorFrame(code=ErrorCode.INTERNAL, message=f"{hook} failed: {exc}", fatal=True))
        session.end(reason=f"{hook}_failed")

    # ─── Driving what the brain yields ──────────────────────────────────

    async def _drive(self, session: Session, turn_id: int, gen: AsyncGenerator[Any, None]) -> None:
        """Pull one generator to exhaustion, putting each unit of speech on the wire.

        On a barge-in the driving task is cancelled: the generator is *closed*,
        not abandoned, so the brain's ``finally`` blocks run. A unit left open by
        anything *else* is closed on the wire, so a brain that crashes mid-speech
        does not leave the runtime waiting for a chunk that will never come.

        Each unit's text is kept as it goes out, and handed back on that unit's
        :class:`~voqalize.sdk.Finalize` as ``generated``. Voqalize reports the
        heard prefix and nothing more, so this end holds what the prefix is a
        prefix *of* — and a cut unit is the two of them differing.

        The id minted for a unit is written onto the ``SpeechStart`` the brain
        yielded, so the brain can name it to ``session.cancel_speech``. A unit
        the brain cancelled is closed by that cancel: its later chunks and its
        ``SpeechEnd`` are dropped here, and a new ``SpeechStart`` may follow it
        directly. Dropped chunks are not ``generated`` — that is what went on
        the wire.

        A unit Voqalize finalized while it was still open is closed the same
        way. That is how a cancel of an *earlier* unit lands on the one still
        streaming, because the cut stops every unit queued so far: the unit has
        had its one Finalize, so nothing more of it goes out.
        """
        speech_id: int | None = None
        cut = False
        try:
            async for event in gen:
                closed = speech_id is not None and session._is_closed(speech_id)
                if isinstance(event, SpeechStart):
                    if speech_id is not None and not closed:
                        raise WireError("SpeechStart inside an open speech unit")
                    speech_id = session._next_speech_id()
                    # Frozen for the brain, written once here: the id is minted,
                    # never chosen, and this is the one place it is minted.
                    object.__setattr__(event, "speech_id", speech_id)
                    self._generated[speech_id] = ""
                    self.emit(SpeechStartFrame(speech_id=speech_id, turn_id=turn_id))
                elif isinstance(event, SpeechChunk):
                    if speech_id is None:
                        raise WireError("SpeechChunk outside a speech unit")
                    if event.text and not closed:
                        self._generated[speech_id] += event.text
                        self.emit(SpeechChunkFrame(speech_id=speech_id, text=event.text))
                elif isinstance(event, SpeechEnd):
                    if speech_id is None:
                        raise WireError("SpeechEnd with no open speech unit")
                    if closed:
                        session._withhold_end(speech_id)
                    else:
                        self.emit(SpeechEndFrame(speech_id=speech_id))
                    speech_id = None
                else:
                    raise WireError(f"a brain may not yield {type(event).__name__}")
        except asyncio.CancelledError:
            cut = True
            raise
        finally:
            if speech_id is not None and not cut:
                if session._is_closed(speech_id):
                    session._withhold_end(speech_id)
                else:
                    self.emit(SpeechEndFrame(speech_id=speech_id))
            await gen.aclose()

    def _spawn_turn(
        self, session: Session, turn_id: int, gen: AsyncGenerator[Speech, None]
    ) -> None:
        """Spawn, never await: ``handle_frame`` must return promptly so the runner
        keeps dispatching, and the response streams out of the spawned task."""
        if turn_id <= self._watermark:
            # Already interrupted before it started. Close the generator so the
            # brain's `finally` blocks still run.
            self.spawn(gen.aclose())
            return
        task = asyncio.create_task(
            self._run_turn(session, turn_id, gen), name=f"turn-{session.id}-{turn_id}"
        )
        self._turns[task] = turn_id
        task.add_done_callback(lambda t: self._turns.pop(t, None))

    async def _run_turn(
        self, session: Session, turn_id: int, gen: AsyncGenerator[Speech, None]
    ) -> None:
        token = _current_turn.set(turn_id)
        try:
            await self._drive(session, turn_id, gen)
        except asyncio.CancelledError:
            raise  # a barge-in cut the turn; Voqalize finalizes the unit it cut
        except Exception:
            logger.exception("brain: turn failed (session {}, turn {})", session.id, turn_id)
        finally:
            _current_turn.reset(token)

    async def _raise_watermark(self, through_turn: int) -> None:
        """Every turn at or through ``through_turn`` is dead.

        Nothing goes back on the wire: Voqalize set the watermark, so it already
        knows. A turn opened above it keeps the floor.
        """
        self._watermark = max(self._watermark, through_turn)
        for task, turn_id in list(self._turns.items()):
            if turn_id <= self._watermark:
                await _cancel(task)

    async def _cancel_turns(self) -> None:
        for task in list(self._turns):
            await _cancel(task)
        self._turns.clear()

    # ─── The app ────────────────────────────────────────────────────────

    def _deliver_rtvi(self, session: Session, frame: RTVIFrame) -> None:
        self.spawn(
            self._run_rtvi(session, RTVIMessage(type=frame.type, data=frame.data, id=frame.id))
        )

    async def _run_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        try:
            handled: Any = self._brain.on_rtvi(session, msg)
            if isinstance(handled, AsyncGenerator):
                # A `yield` anywhere in the body makes it a generator. Say so,
                # rather than let it surface as "object async_generator can't be
                # used in 'await' expression".
                await handled.aclose()
                raise WireError(
                    "on_rtvi must not be a generator: an app message never takes "
                    "the floor. Use session.dispatch(...) to render, "
                    "session.send_rtvi(...) to answer and session.end() to hang up."
                )
            await handled
        except asyncio.CancelledError:
            raise
        except Exception:
            logger.exception("brain: on_rtvi failed for {!r}", msg.type)


async def _cancel(task: asyncio.Task[Any]) -> None:
    if task.done():
        return
    task.cancel()
    with contextlib.suppress(asyncio.CancelledError, Exception):
        await task


async def _nothing() -> AsyncGenerator[Any, None]:
    """Yields nothing — the default for a callback that declines the floor."""
    for _ in ():
        yield


async def _just_run(coro: Awaitable[None]) -> AsyncGenerator[Any, None]:
    """Run a speaking callback that turned out not to be a generator.

    A callback body with no ``yield`` anywhere is an ordinary coroutine, not an
    async generator, and Python decides that from the source rather than the
    annotation — so a turn that only ends the call or only updates the screen is
    silently the wrong kind of object::

        async def on_user_idle(self, session, idle):
            if idle.level >= 3:
                session.end(reason="idle")

    That is the obvious way to write it and it never speaks. Running it is the
    only reading that is not a silent no-op.
    """
    await coro
    for _ in ():
        yield


def _speech(result: Any) -> AsyncGenerator[Any, None]:
    """Whatever a speaking callback returned, as something to drive."""
    if isinstance(result, AsyncGenerator):
        return result
    return _just_run(result)


async def _one_unit(opening: str) -> AsyncGenerator[Speech, None]:
    """The opening line as one speech unit."""
    yield SpeechStart()
    yield SpeechChunk(opening)
    yield SpeechEnd()


# ─── Entry points ─────────────────────────────────────────────────────────────


def _adapter_for(brain: Brain, emitter: Emitter) -> SessionAdapter:
    """Host an already-constructed ``Brain`` as a session adapter, with no socket
    anywhere — the seam tests drive the brain through. Hosting uses
    :func:`_brain_factory`, which builds one per session."""
    return _BrainAdapter(brain, emitter)


def _brain_factory(build: type[Brain] | Callable[[], Brain]) -> SessionFactory:
    """A ``SessionFactory`` that builds a fresh brain per session.

    ``build`` is a zero-arg callable returning a ``Brain`` — a subclass, or a
    closure capturing injected dependencies (``lambda: OrderBrain(catalog)``)."""

    def _factory(emitter: Emitter) -> SessionAdapter:
        return _BrainAdapter(build(), emitter)

    return _factory


async def serve(brain_cls: type[Brain] | Callable[[], Brain], **cortex_kwargs: Any) -> None:
    """Host ``brain_cls`` over the Cortex relay until the connection closes
    permanently — for a process that cannot accept an inbound WebSocket.

    ``await serve(MyBrain, api_key=..., version=..., cortex_url=...)``. Blocking by
    design: it runs every session on this one connection, and the caller decides
    where that call lives. When your application owns a WebSocket route, use
    :func:`voqalize.sdk.run_session` there instead.
    """
    await CortexAgent(factory=_brain_factory(brain_cls), **cortex_kwargs).run()
