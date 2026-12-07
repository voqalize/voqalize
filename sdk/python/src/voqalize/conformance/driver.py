"""``VoqalizeDriver`` — a wire-compliant stand-in for Voqalize, seen from a brain's
point of view.

The driver *is* the "compliant voqalize": it dials a brain over one session leg,
speaks the shipped protobuf wire, and plays out the brain's responses the way
real Voqalize does — minting a turn id per stimulus, auto-finalizing each speech
unit with *heard-truth* text, and cutting a barge-in with the
interruption watermark. Everything the brain sends back is decoded, timestamped,
and recorded so scenarios can assert the wire's MUSTs against a structured
record.

A brain's ``SpeechCancel`` is honoured the way real Voqalize honours it: the
driver advertises the capability on ``SessionStart`` (clear
:attr:`VoqalizeDriver.capabilities` to play a Voqalize that predates it), cuts
the unit's simulated playout, and answers with the unit's ``Finalize`` and
nothing else. The turn stays open.

Turns end the way they end on a real call: the wire carries no "the brain is
done" frame, so a turn is over when every speech unit it opened has closed
and the brain has gone quiet. Real Voqalize has no more than that either.

What the driver deliberately does *not* do: audio, VAD, STT/TTS, WebRTC. Playout
is modelled as "the whole unit is heard unless barged in", which is all the
conformance surface of the wire needs.
"""

from __future__ import annotations

import asyncio
import contextlib
from collections.abc import Callable
from dataclasses import dataclass, field

from websockets.exceptions import ConnectionClosed

from voqalize.sdk.wire import (
    WIRE_VERSION,
    CancelFrame,
    Capability,
    ConfigureFrame,
    ConfigureRequest,
    EndFrame,
    ErrorCode,
    ErrorFrame,
    FinalizeFrame,
    Frame,
    InterruptionFrame,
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
from voqalize.sdk.wire.serializer import WireSerializer

from .wire_voqalize import DirectConnection

# ``SessionStart`` is turn 1 — the brain's opening line answers it like any
# other stimulus, so there is no sentinel turn and no unbound speech.
GREETING_TURN = 1

# The control leg's ops, by the frame that carries each. The driver answers every
# one, because Voqalize does — a brain awaiting an answer that never comes is the
# one failure the wire promises cannot happen.
REQUEST_OPS: dict[type[Frame], str] = {
    ConfigureFrame: "configure",
}

# ─── the conformance backchannel ─────────────────────────────────────────────
#
# The wire deliberately never carries the brain's *committed* conversation — the
# brain only ever sends speech *output* frames, so heard-truth (what the brain
# recorded for the LLM) is not observable from the wire alone. There is no
# history-request frame, and we do not add one: the wire stays frozen.
#
# Instead the driver reuses the RTVI tunnel the wire already has (``client-message``
# app→brain, ``ui-command`` brain→app, the same lane real UIs use — opaque to
# Voqalize, which just relays it). A conformance-aware brain opts in by answering
# one namespaced client message with its committed state.
# Because the SDK *owns* ``session.conversation``, that answer can be produced by
# the framework once (see ``reference.conformance_state``) and every brain built
# on the SDK inherits it — the customer's brain code writes nothing.
CONFORMANCE_DUMP_EVENT = "__voqal.conformance.dump"
CONFORMANCE_STATE_ACTION = "__voqal.conformance.state"


@dataclass
class Recorded:
    """One brain→voice frame, timestamped on the driver's monotonic clock."""

    frame: Frame
    t: float


@dataclass
class SpeechObs:
    """The driver's observation of a single speech unit (brain output)."""

    speech_id: int
    started_t: float
    ended: bool = False
    ended_t: float | None = None
    texts: list[str] = field(default_factory=list)
    text_times: list[float] = field(default_factory=list)
    # A ``SpeechCancel`` closed this unit — its own, or one naming an earlier
    # unit of the turn, since the cut stops every unit queued so far. ``ended``
    # is set too, and anything it sends for the unit afterwards is ignored
    # rather than recorded.
    cancelled: bool = False

    @property
    def text(self) -> str:
        return "".join(self.texts)

    @property
    def spoke(self) -> bool:
        return bool(self.texts)


@dataclass
class TurnObs:
    """The driver's observation of one turn (1 = the session's opening line)."""

    turn_id: int
    units: list[SpeechObs] = field(default_factory=list)
    finalized: set[int] = field(default_factory=set)

    @property
    def completed(self) -> bool:
        """Every bracket the brain opened for this turn, it closed. The wire has
        no end-of-turn frame; this is what "the brain finished" means."""
        return bool(self.units) and all(unit.ended for unit in self.units)

    def unit(self, speech_id: int) -> SpeechObs | None:
        for unit in self.units:
            if unit.speech_id == speech_id:
                return unit
        return None


@dataclass
class Turn:
    """The result of one driven turn (a ``user_says`` or ``barge_in``)."""

    turn_id: int
    units: list[SpeechObs]
    completed: bool
    interrupted: bool = False
    # For a barge-in: the partial heard-truth the driver finalized the cut
    # unit with (what the user actually heard before the interruption).
    # ``""`` means the barge landed before any audio played; ``None`` means the
    # turn was not a barge-in (or no unit was open to cut).
    heard: str | None = None

    @property
    def text(self) -> str:
        return " ".join(unit.text for unit in self.units if unit.spoke)


class VoqalizeDriver:
    """Drives a brain over one direct session, standing in for Voqalize.

    Typical lifecycle::

        driver = VoqalizeDriver(conn, session_id=sid)
        await driver.open()
        await driver.start_session()          # brain greets
        turn = await driver.user_says("hi")   # a user turn, auto-finalized
        await driver.end_session()
        await driver.aclose()
    """

    def __init__(
        self,
        conn: DirectConnection,
        *,
        session_id: str,
        default_timeout: float = 5.0,
        quiet_for: float = 0.25,
    ) -> None:
        self._conn = conn
        self.session_id = session_id
        self.default_timeout = default_timeout
        self.quiet_for = quiet_for
        self._ser = WireSerializer()

        # SessionStart is turn 1, so the first stimulus after it is turn 2.
        self._turn_seq = GREETING_TURN

        # Recorded / decoded brain output.
        self.log: list[Recorded] = []
        self.rtvi: list[RTVIFrame] = []
        self.ui_commands: list[dict] = []
        self.errors: list[ErrorFrame] = []
        # Every configure request the brain made, in wire order.
        self.requests: list[ConfigureRequest] = []
        # Ops to refuse, op name → the reason Voqalize gives. A scenario sets one to
        # exercise the path where a brain asks for something Voqalize will not do.
        self.reject: dict[str, str] = {}
        # The kind each refusal names, op name → code, carried on the Response
        # beside the reason. An op refused without one plays a Voqalize that
        # predates the code.
        self.reject_codes: dict[str, ErrorCode] = {}
        # Ops to leave unanswered, for the one case the wire cannot promise
        # away: a Voqalize that stopped answering mid-call.
        self.withhold: set[str] = set()
        # What ``SessionStart`` advertises. Clear it before ``start_session`` to
        # play a Voqalize that predates a capability: the frame is then skipped,
        # as an older Voqalize skips a body it does not know.
        self.capabilities: set[Capability] = {
            Capability.SPEECH_CANCEL,
            Capability.STRING_CONFIG,
            Capability.TURN_STEPS,
            Capability.REDIAL,
            Capability.LATE,
            Capability.STT_MODEL,
        }
        # Every ``SpeechCancel`` the brain sent, in wire order, honoured or not.
        self.cancels: list[SpeechCancelFrame] = []
        # Every ``TurnStep`` the brain sent, in wire order: each model request and
        # tool of every turn. Recorded and never answered, as Voqalize does.
        self.steps: list[TurnStepFrame] = []
        # The heard text a cancelled unit is finalized with. The default is
        # everything that arrived before the cut — the unit played up to the
        # cancel. A scenario that wants a cut mid-playout, which is the case a
        # brain reads as interrupted, returns a shorter prefix.
        self.heard_on_cancel: Callable[[SpeechObs], str] = lambda unit: unit.text
        self.turns: dict[int, TurnObs] = {}
        # Which turn each open speech unit belongs to: only ``SpeechStart``
        # names the turn, chunks and ends name the unit.
        self._speech_turn: dict[int, int] = {}

        # Wakeups and lifecycle signalling.
        self._tick = asyncio.Event()
        self._closed = asyncio.Event()
        self.close_code: int | None = None
        self._reader: asyncio.Task[None] | None = None
        self._loop: asyncio.AbstractEventLoop | None = None

    # ─── lifecycle ────────────────────────────────────────────────────────────

    async def open(self) -> None:
        self._loop = asyncio.get_running_loop()
        await self._conn.connect()
        self._reader = asyncio.create_task(self._read_loop())

    async def aclose(self) -> None:
        if self._reader is not None:
            self._reader.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await self._reader
        await self._conn.close()

    def _now(self) -> float:
        assert self._loop is not None
        return self._loop.time()

    # ─── reader ───────────────────────────────────────────────────────────────

    async def _read_loop(self) -> None:
        while True:
            try:
                payload = await self._conn.recv_payload()
            except ConnectionClosed as exc:
                self.close_code = exc.rcvd.code if exc.rcvd is not None else None
                self._closed.set()
                self._wake()
                return
            if not payload:
                continue
            frame = await self._ser.deserialize_message(payload)
            if frame is not None:
                await self._route(frame, self._now())
            self._wake()

    def _wake(self) -> None:
        self._tick.set()
        self._tick.clear()

    async def _route(self, frame: Frame, t: float) -> None:
        self.log.append(Recorded(frame, t))

        if isinstance(frame, SpeechStartFrame):
            io = self.turns.setdefault(frame.turn_id, TurnObs(frame.turn_id))
            io.units.append(SpeechObs(frame.speech_id, started_t=t))
            self._speech_turn[frame.speech_id] = frame.turn_id
        elif isinstance(frame, SpeechChunkFrame):
            unit = self._unit_obs(frame.speech_id)
            if unit is not None and not unit.cancelled:
                unit.texts.append(frame.text)
                unit.text_times.append(t)
        elif isinstance(frame, SpeechEndFrame):
            unit = self._unit_obs(frame.speech_id)
            if unit is not None and not unit.cancelled:
                unit.ended = True
                unit.ended_t = t
        elif isinstance(frame, SpeechCancelFrame):
            self.cancels.append(frame)
            if Capability.SPEECH_CANCEL in self.capabilities:
                await self._cut(frame.speech_id, t)
        elif isinstance(frame, RTVIFrame):
            self.rtvi.append(frame)
            if frame.type is RTVIType.UI_COMMAND and isinstance(frame.data, dict):
                self.ui_commands.append(frame.data)
        elif isinstance(frame, ErrorFrame):
            self.errors.append(frame)
        elif isinstance(frame, TurnStepFrame):
            self.steps.append(frame)
        elif isinstance(frame, ConfigureFrame):
            self.requests.append(frame)
            op = REQUEST_OPS[type(frame)]
            if op in self.withhold:
                return
            detail = self.reject.get(op, "")
            await self._send(
                ResponseFrame(
                    request_id=frame.request_id,
                    accepted=not detail,
                    detail=detail,
                    code=self.reject_codes.get(op) if detail else None,
                )
            )

    def _unit_at(self, speech_id: int) -> tuple[TurnObs | None, SpeechObs | None]:
        io = self.turns.get(self._speech_turn.get(speech_id, -1))
        return io, (io.unit(speech_id) if io is not None else None)

    def _unit_obs(self, speech_id: int) -> SpeechObs | None:
        return self._unit_at(speech_id)[1]

    async def _cut(self, speech_id: int, t: float) -> None:
        """Honour one ``SpeechCancel`` the way Voqalize does.

        An id the session never opened is a non-fatal protocol error. A unit
        already finalized, or already cancelled, is a no-op: its one Finalize has
        gone. Otherwise the unit closes here, and its Finalize carries
        :attr:`heard_on_cancel`. Units of the same turn opened before it and not
        yet finalized are still playing, and Voqalize's cut stops them too: each
        is finalized first, through the same :attr:`heard_on_cancel`, so
        Finalizes still go out oldest first and a brain is not told an earlier
        unit was heard in full because the driver said so. Units opened after it are inside the fence too, as they are on
        real Voqalize, whose cut stops the whole floor: queued behind the cut,
        none of them was heard, and each is closed and finalized empty, still
        streaming or not. Nothing else is sent: no acknowledgement and no
        ``Interruption``.
        """
        io, unit = self._unit_at(speech_id)
        if io is None or unit is None:
            await self._send(
                ErrorFrame(
                    code=ErrorCode.PROTOCOL,
                    message=f"SpeechCancel names speech {speech_id}, which this session never opened",
                    fatal=False,
                )
            )
            return
        if unit.cancelled or speech_id in io.finalized:
            return
        unit.cancelled = True
        if not unit.ended:
            unit.ended = True
            unit.ended_t = t
        index = io.units.index(unit)
        for earlier in io.units[:index]:
            if earlier.ended and earlier.speech_id not in io.finalized:
                await self._send(
                    FinalizeFrame(
                        speech_id=earlier.speech_id, heard_text=self.heard_on_cancel(earlier)
                    )
                )
                io.finalized.add(earlier.speech_id)
        await self._send(FinalizeFrame(speech_id=speech_id, heard_text=self.heard_on_cancel(unit)))
        io.finalized.add(speech_id)
        for later in io.units[index + 1 :]:
            if later.speech_id in io.finalized:
                continue
            later.cancelled = True
            if not later.ended:
                later.ended = True
                later.ended_t = t
            await self._send(FinalizeFrame(speech_id=later.speech_id, heard_text=""))
            io.finalized.add(later.speech_id)

    # ─── sending ───────────────────────────────────────────────────────────────

    async def _send(self, frame: Frame) -> None:
        """Serialize and send one voice→brain frame."""
        await self._conn.send_payload(await self._ser.serialize(frame))

    def next_turn(self) -> int:
        """Mint the next turn id — Voqalize stamps every stimulus it commits."""
        self._turn_seq += 1
        return self._turn_seq

    # ─── waiting ─────────────────────────────────────────────────────────────

    async def _wait_for(self, predicate, *, timeout: float | None = None) -> bool:
        """Wait until ``predicate()`` is true or the socket closes. Returns
        whether the predicate held (False on timeout / close)."""
        timeout = self.default_timeout if timeout is None else timeout
        deadline = self._now() + timeout
        while True:
            if predicate():
                return True
            if self._closed.is_set():
                return predicate()
            remaining = deadline - self._now()
            if remaining <= 0:
                return predicate()
            try:
                await asyncio.wait_for(self._tick.wait(), timeout=remaining)
            except TimeoutError:
                return predicate()

    async def _quiesce(self, quiet_for: float, *, timeout: float) -> None:
        """Wait until no brain frame arrives for ``quiet_for`` seconds (or timeout)."""
        deadline = self._now() + timeout
        while self._now() < deadline and not self._closed.is_set():
            n = len(self.log)
            try:
                await asyncio.wait_for(self._tick.wait(), timeout=quiet_for)
            except TimeoutError:
                if len(self.log) == n:
                    return

    # ─── high-level driver operations ──────────────────────────────────────────

    async def start_session(
        self,
        *,
        init: dict | None = None,
        finalize_greeting: bool = True,
        greeting_timeout: float = 3.0,
        quiet_for: float | None = None,
    ) -> Turn | None:
        """Send ``SessionStart`` (turn 1) and, if the brain greets, play out and
        finalize that turn. Returns the greeting turn, or ``None`` if the brain
        did not greet within the timeout.

        The opening line answers ``SessionStart`` the way any turn answers its
        stimulus: the driver waits for a closed bracket plus a short quiescence,
        then finalizes the unit (heard-truth)."""
        await self._send(
            SessionStartFrame(
                session_id=self.session_id,
                turn_id=GREETING_TURN,
                init=init or {},
                wire_version=WIRE_VERSION,
                capabilities=frozenset(self.capabilities),
            )
        )
        got = await self._wait_for(
            lambda: (
                (io := self.turns.get(GREETING_TURN)) is not None
                and any(unit.ended for unit in io.units)
            ),
            timeout=greeting_timeout,
        )
        if not got:
            return None
        # Quiesce before finalizing, so nothing is still in flight.
        await self._quiesce(self._quiet(quiet_for), timeout=greeting_timeout)
        io = self.turns.get(GREETING_TURN)
        if io is None or not io.units:
            return None
        if finalize_greeting:
            await self._finalize_completed(io)
        return Turn(
            turn_id=GREETING_TURN,
            units=list(io.units),
            completed=io.completed,
        )

    async def user_says(
        self,
        text: str,
        *,
        timeout: float | None = None,
        finalize: bool = True,
        quiet_for: float | None = None,
        language: str = "",
    ) -> Turn:
        """Drive one user turn: send ``UserMessage``, play out the brain's response,
        and finalize each spoken unit with heard-truth text. Returns
        the observed :class:`Turn`. ``language`` is the tag the recognizer says
        it heard the turn in."""
        timeout = self.default_timeout if timeout is None else timeout
        turn_id = self.next_turn()
        await self._send(UserMessageFrame(turn_id=turn_id, text=text, language=language))
        return await self._play_out(
            turn_id, timeout=timeout, finalize=finalize, quiet_for=quiet_for
        )

    def _quiet(self, quiet_for: float | None) -> float:
        return self.quiet_for if quiet_for is None else quiet_for

    async def _play_out(
        self, turn_id: int, *, timeout: float, finalize: bool, quiet_for: float | None = None
    ) -> Turn:
        """Play out the brain's response to an already-opened turn, then finalize
        each spoken unit with heard-truth text. Shared by ``user_says``
        / ``user_idle`` / ``barge_in`` — every Voqalize-opened turn plays out
        identically.

        The wire carries no end-of-turn frame, so "the brain is done" is: every
        bracket it opened has closed, and it has then stayed quiet for ``quiet_for``
        (a multi-unit turn opens the next bracket immediately after closing the
        last, so a closed bracket alone is not enough). A brain with a watchdog that
        speaks late needs a window longer than that watchdog."""
        await self._wait_for(
            lambda: (io := self.turns.get(turn_id)) is not None and io.completed,
            timeout=timeout,
        )
        await self._quiesce(self._quiet(quiet_for), timeout=timeout)
        io = self.turns.setdefault(turn_id, TurnObs(turn_id))
        if finalize:
            await self._finalize_completed(io)
        return Turn(turn_id, list(io.units), completed=io.completed)

    async def user_idle(
        self,
        *,
        level: int = 1,
        idle_ms: int = 30000,
        timeout: float | None = None,
        finalize: bool = True,
        quiet_for: float | None = None,
    ) -> Turn:
        """Drive an idle trigger: Voqalize opened a fresh turn because the user
        went silent past the idle timeout (``UserIdle``). The brain's
        ``on_user_idle`` may re-engage; play out its response exactly like a spoken
        turn (or observe an empty turn if it chose to stay silent)."""
        timeout = self.default_timeout if timeout is None else timeout
        turn_id = self.next_turn()
        await self._send(UserIdleFrame(turn_id=turn_id, level=level, idle_ms=idle_ms))
        return await self._play_out(
            turn_id, timeout=timeout, finalize=finalize, quiet_for=quiet_for
        )

    async def barge_in(
        self,
        text: str,
        *,
        speak_delay: float = 0.15,
        wait_for_speech: bool = True,
        wait_for_complete: bool = False,
        heard_prefix: str | None = None,
        interrupts: int = 1,
        timeout: float | None = None,
    ) -> Turn:
        """Drive a user barge-in: start a turn, let the brain begin speaking, then
        raise the interruption watermark through that turn. Finalize the cut unit
        with a partial heard-truth and return it on :attr:`Turn.heard`.

        Nothing comes back: the watermark is state, not an event, so the driver
        waits for the brain to go quiet rather than for an acknowledgement.

        The driver *is* Voqalize here, so it dictates the finalized ``heard_text`` —
        which is exactly what removes the timing nondeterminism of a real barge-in
        and lets scenarios assert the recorded heard text against a known string.
        By default the heard-truth is *what actually arrived before the cut*
        (``cut.text``); pass ``heard_prefix`` to override it explicitly.

        Those two defaults interact, and a scenario asserting on the brain's side
        has to know it. A brain reads a unit as cut by comparing the heard prefix
        against the text it generated, so a unit whose every chunk reached the
        driver before the watermark landed reads as *complete* on the brain's side
        even though :attr:`Turn.interrupted` is set here. Pass ``heard_prefix`` to
        model a unit the user genuinely talked over mid-playout.

        Timing knobs, from earliest cut to latest:

        * ``wait_for_speech=False`` — barge after a fixed short ``speak_delay``,
          regardless of whether the brain has spoken. Models a barge *before any
          audio played* (heard-truth empty; a conformant brain then commits no
          assistant message at all) — or, with a model that pauses before its first
          token, a barge while the model is invoked but has produced nothing yet.
        * ``wait_for_speech=True`` (default) — wait for the brain to speak, then let
          it go quiet for ``speak_delay`` before barging, so the cut lands cleanly
          between a heard chunk and an un-heard tail (the mid-partial case).
        * ``wait_for_complete=True`` — wait until the cut unit's bracket has
          *closed* (the reply fully generated and, on the far side, persisted by the
          framework) before barging its playout. Models a barge during the playout of
          an already-complete reply: the framework has the whole generated turn, yet
          the user heard only ``heard_prefix``. Implies waiting past ``wait_for_speech``.

        ``interrupts`` (default 1) sends that many ``InterruptionFrame``s back-to-back —
        a rapid multi-barge that stresses the brain's cancel path. The watermark is
        idempotent, so the repeats must change nothing; the teardown of the open
        bracket must still land its ``SpeechEnd``."""
        timeout = self.default_timeout if timeout is None else timeout
        turn_id = self.next_turn()
        await self._send(UserMessageFrame(turn_id=turn_id, text=text))

        if wait_for_complete:
            # Let the reply fully generate — the bracket closes — then barge its
            # playout with a known heard prefix.
            await self._wait_for(
                lambda: (
                    (io := self.turns.get(turn_id)) is not None
                    and any(unit.ended for unit in io.units)
                ),
                timeout=timeout,
            )
            await self._quiesce(speak_delay if speak_delay > 0 else 0.05, timeout=timeout)
        elif wait_for_speech:
            # Let the brain open a bracket and speak at least a little, then settle.
            await self._wait_for(
                lambda: any(unit.spoke for unit in self.turns.get(turn_id, TurnObs(turn_id)).units),
                timeout=timeout,
            )
            if speak_delay > 0:
                await self._quiesce(speak_delay, timeout=speak_delay * 2)
        else:
            # Barge before any audio can play: wait a fixed, short beat only.
            await asyncio.sleep(speak_delay)

        cut = self._cut_unit(turn_id)

        for _ in range(max(1, interrupts)):
            await self._send(InterruptionFrame(through_turn=turn_id))
        # The watermark is not acknowledged, so "the brain stopped" is the brain
        # going quiet — including the ``SpeechEnd`` that closes the cut bracket.
        await self._quiesce(self._quiet(None), timeout=timeout)

        io = self.turns.setdefault(turn_id, TurnObs(turn_id))
        heard: str | None = None
        if cut is not None:
            heard = heard_prefix if heard_prefix is not None else cut.text
            await self._send(FinalizeFrame(speech_id=cut.speech_id, heard_text=heard))
            io.finalized.add(cut.speech_id)
        return Turn(
            turn_id,
            list(io.units),
            completed=io.completed,
            interrupted=True,
            heard=heard,
        )

    def _cut_unit(self, turn_id: int) -> SpeechObs | None:
        """The unit in flight when the barge-in lands: prefer the last one
        still open (no end), else the last one observed."""
        io = self.turns.get(turn_id)
        if io is None or not io.units:
            return None
        for unit in reversed(io.units):
            if not unit.ended:
                return unit
        return io.units[-1]

    async def _finalize_completed(self, io: TurnObs) -> None:
        """Finalize every ended, not-yet-finalized unit in ``io`` with heard-truth
        = exactly what the brain emitted (never generated).

        A bracket that carried no text is answered too, as ``heard_text=""``.
        Voqalize enrols a unit when it opens, not when its first chunk arrives, so
        a brain is owed one finalize per bracket it opened and a silent bracket is
        not an exception. A driver that quietly dropped those would pass a brain
        whose finalize pairing then runs one behind in production."""
        for unit in io.units:
            if unit.speech_id in io.finalized or not unit.ended:
                continue
            await self._send(FinalizeFrame(speech_id=unit.speech_id, heard_text=unit.text))
            io.finalized.add(unit.speech_id)

    # ─── the RTVI tunnel ─────────────────────────────────────────────────────

    async def send_rtvi(
        self, type: RTVIType, data: object = None, *, id: str | None = None
    ) -> None:
        """Send one app→brain RTVI message.

        Voqalize forwards every whitelisted type to ``on_rtvi`` without
        interpreting it, and that callback cannot speak — so there is nothing to
        wait for here. No ``turn_id``: an app message opens no turn."""
        await self._send(RTVIFrame(type=type, data=data, id=id))

    async def send_ui_event(self, event: str, payload: dict | None = None) -> None:
        """Send one app→brain ``ui-event`` — what ``client.sendUIEvent`` puts on the
        wire, and what :class:`~voqalize.sdk.AppEvents` reads."""
        await self.send_rtvi(RTVIType.UI_EVENT, {"event": event, "payload": payload or {}})

    async def send_client_message(self, t: str, d: dict | None = None) -> None:
        """Send an RTVI ``client-message`` in the ``{"t": ..., "d": ...}`` shape a
        stock pipecat client sends."""
        await self.send_rtvi(RTVIType.CLIENT_MESSAGE, {"t": t, "d": d or {}})

    async def wait_closed(self, *, timeout: float | None = None) -> int | None:
        """Wait for the brain to close the socket; return the close code (or None)."""
        await self._wait_for(self._closed.is_set, timeout=timeout)
        return self.close_code

    async def collect_ui_commands(
        self, *, min_count: int = 1, timeout: float | None = None
    ) -> list[dict]:
        """Wait until at least ``min_count`` UI commands have arrived; return them all.

        Each is an RTVI ``ui-command`` body: ``{"command": ..., "payload": {...}}``."""
        await self._wait_for(lambda: len(self.ui_commands) >= min_count, timeout=timeout)
        return list(self.ui_commands)

    async def dump_conversation(self, *, timeout: float | None = None) -> dict:
        """Ask a cooperating brain to echo its committed session state
        (conversation / app-events / outcomes) over the ordinary action lane, and
        return it.

        This is the conformance *backchannel* — the only way to observe the brain's
        heard-truth history, which the wire never carries (see
        :data:`CONFORMANCE_DUMP_EVENT`). The driver sends the namespaced
        ``__voqal.conformance.dump`` client message; a conformance-aware brain answers
        with a ``__voqal.conformance.state`` action carrying its committed
        ``session.conversation``. Returns that action's payload. No change to the
        wire — just a cooperation convention on the existing RTVI tunnel."""
        before = len(self.ui_commands)
        await self.send_client_message(CONFORMANCE_DUMP_EVENT)
        await self._wait_for(
            lambda: any(
                c.get("command") == CONFORMANCE_STATE_ACTION for c in self.ui_commands[before:]
            ),
            timeout=timeout,
        )
        for c in reversed(self.ui_commands):
            if c.get("command") == CONFORMANCE_STATE_ACTION:
                return c.get("payload") or {}
        raise TimeoutError(f"brain did not echo {CONFORMANCE_STATE_ACTION}")

    async def end_session(self, *, timeout: float | None = None) -> None:
        """Send ``End`` and wait for the brain to close the socket."""
        await self._send(EndFrame())
        await self._wait_for(self._closed.is_set, timeout=timeout)

    async def send_cancel(self, reason: str | None = None) -> None:
        await self._send(CancelFrame(reason=reason))
