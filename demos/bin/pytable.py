"""Records what a demo's Python brain answers, for the Go port's tests to match.

    cd demos && uv run --frozen --python 3.12 python bin/pytable.py shopping
    cd demos && uv run --frozen --python 3.12 python bin/pytable.py shopping --check

reads ``shopping/backend-go/testdata/inputs.py``, plays its calls to the real Python
brain and writes ``python.json`` beside it; ``--check`` only fails if the file would
change. In Go, ``demotest.Load`` reads the file and plays the same calls to the port.

The brain, its tools and the SDK's session are the real ones. Only the model is
scripted (:mod:`voqalize_demos.testing`) and only the socket is in memory. Of every
step the file keeps what was spoken, shown and configured, what each tool returned to
the model, and what the model read that it had not read before, a picture as its size and
digest. Of every call it keeps the prompt and the tool declarations. What a tool returned
right before a redial is kept only if the new brain goes on with the conversation:
otherwise no request says.

``inputs.py`` holds what to ask, and nothing else::

    from pytable import call, idle, message, redial, say, tool
    from voqalize_demos._loaded.shopping import catalog

    CALLS = [
        call(tool("open_product", product_id="pixel-8"), tool("go_home")),
        call(message("ui-event", {...}), idle(1), redial(), init={"language": "hi"}),
    ]

    def tables():                      # optional: whatever else the port must equal
        return {"phones": [str(p) for p in catalog.CATALOG]}

    def edges():                       # optional: thousands of cases, for edges.json
        return {"words": [[text, words(text)] for text in texts(random.Random(7), ["ढ़"], 2000)]}

``tables`` is for data. ``edges`` is for the logic: the real functions, asked where their
answer changes (demos/GO.md, "The edges"). It is written to ``edges.json``, one case a line,
which ``demotest.LoadEdges`` reads. :data:`MOMENTS`, :func:`at`, :func:`around` and
:func:`texts` help to ask, and ``call(…, at=moment)`` and ``clock(moment)`` play a call at
another time.

A tool step's model is silent, which shows the most: the fallback line is the brain's
own, and the number of requests says whether the tool holds the turn. Random choices
take the first item, and a backend's clock stands at :data:`NOW` unless told otherwise, as in the parity
bench and as ``BRAINKIT_DETERMINISTIC`` and ``PARITY_NOW`` do in Go.
"""

from __future__ import annotations

import argparse
import asyncio
import base64
import builtins
import contextlib
import copy
import datetime as dt
import hashlib
import importlib.util
import inspect
import json
import os
import random
import sys
import typing
import unicodedata
from collections.abc import Awaitable, Callable, Generator, Iterable, Mapping, Sequence
from dataclasses import dataclass, field
from pathlib import Path
from types import ModuleType
from typing import Any

from google.genai import types
from loguru import logger
from pydantic import BaseModel
from voqalize_demos import discovery
from voqalize_demos.testing import Reply, ScriptedGemini, ScriptedOpenAI

from voqalize.sdk import Action, run_session
from voqalize.sdk.stage import Stage
from voqalize.sdk.wire import frames as wire
from voqalize.sdk.wire.serializer import WireSerializer

DEMOS = Path(__file__).resolve().parents[1]
#: The moment every brain believes it is: a Tuesday, 10:30 in India. The bench's own.
NOW = "2026-12-08T05:00:00+00:00"
FAILSAFE_S = 30.0
#: Where a date goes wrong: both sides of midnight in UTC and in India (18:30 UTC), where
#: the two have different dates, at the end of a month, of a year and of February, and on
#: the days a clock in Europe and in America is moved.
MOMENTS = (
    "2026-12-08T18:29:59+00:00",
    "2026-12-08T18:30:00+00:00",
    "2026-12-08T21:15:00+00:00",
    "2026-12-08T23:59:59+00:00",
    "2026-12-09T00:00:00+00:00",
    "2026-12-12T18:30:00+00:00",  # Saturday in UTC, Sunday in India
    "2026-12-13T19:00:00+00:00",  # Sunday in UTC, Monday in India
    "2026-12-31T18:29:59+00:00",
    "2026-12-31T18:30:00+00:00",
    "2026-12-31T23:59:59.999999+00:00",
    "2027-01-31T20:00:00+00:00",
    "2027-02-28T20:00:00+00:00",
    "2028-02-28T18:30:00+00:00",
    "2028-02-29T23:00:00+00:00",
    "2027-03-14T06:59:59+00:00",
    "2027-03-14T07:00:00+00:00",
    "2027-03-28T00:59:59+00:00",
    "2027-03-28T01:00:00+00:00",
    "2027-10-31T00:30:00+00:00",
    "2027-10-31T01:30:00+00:00",
)


# ─── What inputs.py is written with ──────────────────────────────────────────


@dataclass(frozen=True)
class Step:
    """One thing that happens in a call: ``ask`` is its own key in the file."""

    ask: dict[str, Any]
    replies: tuple[Reply, ...] = ()


@dataclass(frozen=True)
class Call:
    """One call: the page's init data, and its steps in order."""

    steps: tuple[Step, ...]
    init: dict[str, Any] = field(default_factory=dict[str, Any])
    at: str = NOW


def call(*steps: Step, init: dict[str, Any] | None = None, at: str = NOW) -> Call:
    """One call, on a brain of its own, that begins ``at`` a moment."""
    return Call(steps, init or {}, at)


def tool(name: str, /, **fields: Any) -> Step:
    """The model calls one tool and says nothing. ``fields`` are the tool's own, with no
    wrapper; the user is heard to say the tool's name."""
    return say(name, Reply(calls=((name, fields),)))


def say(text: str, *replies: Reply, language: str = "") -> Step:
    """The user says ``text``, and the model answers with ``replies``, one for each
    request; a request after them gets an empty one."""
    return Step({"say": text} | ({"language": language} if language else {}), replies)


def idle(level: int, *replies: Reply) -> Step:
    """The user has been silent for the ``level``-th time in a row."""
    return Step({"idle": level}, replies)


def message(kind: str, data: Any, *replies: Reply) -> Step:
    """The page sends an RTVI message, such as ``message("ui-event", {"event": ...})``."""
    return Step({"message": {"type": kind, "data": data}}, replies)


def redial() -> Step:
    """The socket drops, and Voqalize dials again: a new brain, with the same session id
    and init. What the step holds is that brain's opening."""
    return Step({"redial": True})


def clock(moment: str) -> Step:
    """It is ``moment`` from here on: midnight passes during a call."""
    return Step({"clock": moment})


# ─── What edges() is written with ────────────────────────────────────────────

_now = dt.datetime.fromisoformat(NOW)


@contextlib.contextmanager
def at(moment: str) -> Generator[None]:
    """The backend's clock stands at ``moment`` inside."""
    global _now
    before, _now = _now, dt.datetime.fromisoformat(moment)
    try:
        yield
    finally:
        _now = before


def around(*limits: float) -> list[int | float]:
    """Each limit, what is next to it as a whole number and as a float, its negative, and
    zero."""
    out: dict[str, int | float] = {}
    for limit in (0, *limits):
        near = [limit - 1, limit, limit + 1, limit - 0.5, limit + 0.5, limit - 1e-9, limit + 1e-9]
        for n in (*near, float(limit), -limit):
            out[repr(n)] = n
    return list(out.values())


#: What a text hides that a port reads otherwise: spaces only one language knows, signs
#: of no width, letters that change length with their case, digits that are not ASCII,
#: quotes that repr() turns on, and two characters for one letter.
ODD = (
    "", " ", "  ", "\t", "\n", "\r\n", "\x1c", "\x1f", "\x85", "\xa0", "\u2009", "\u3000",
    "\u200b", "\u200d", "\ufeff", "\u0301", "\u093c", "\u0130", "\u0131", "\xdf", "\u1e9e",
    "\u03a3", "\u03c2", "\u017f", "\ufb01", "\u212a", "0", "\u0663", "\u096b", "\uff15", "\xb2", "\xbd",
    "'", '"', "\\", "\x00", "\u2019", "-", "\u2013", "\u2014", ".", ",", "_", "%",
    "\xe9", "e\u0301", "\u095c", "\u0921\u093c", "\u095d", "\u0922\u093c", "क", "ñ", "😀",
    "\U0001f468\u200d\U0001f469",
)  # fmt: skip


def texts(rng: random.Random, words: Iterable[str], count: int) -> list[str]:
    """``words`` as they are, in every case and Unicode form, cut short and with
    :data:`ODD` before, in and after them; then random joins of all that, ``count`` in all
    or a little more. The same ``rng`` gives the same texts."""
    words = list(dict.fromkeys(words))
    forms = list(words)
    for w in words:
        forms += [w.upper(), w.lower(), w.title(), w.swapcase(), w.casefold()]
        forms += [unicodedata.normalize(form, w) for form in ("NFC", "NFD", "NFKC", "NFKD")]
        forms += [w[:-1], w[1:], w + w]
    forms = list(dict.fromkeys(forms))
    out = dict.fromkeys([*forms, *ODD])
    for _ in range(20 * count):
        if len(out) >= count:
            break
        w, odd = rng.choice(forms or [""]), rng.choice(ODD)
        cut = rng.randint(0, len(w))
        joined = "".join(
            rng.choice((rng.choice(forms or [""]), rng.choice(ODD), " "))
            for _ in range(rng.randint(2, 6))
        )
        out[rng.choice((odd + w, w + odd, w[:cut] + odd + w[cut:], joined))] = None
    return list(out)


# ─── The model ───────────────────────────────────────────────────────────────


@dataclass
class _Request:
    dial: int  # which socket it came from: 0 before the first redial
    prompt: str
    items: list[Any]
    declarations: list[Any]


class _Played:
    """Mixed into a scripted client: replies in order, whatever the user said."""

    def __init__(self) -> None:
        super().__init__()
        self.next: list[Reply] = []
        self.played: list[Reply] = []
        self.asked: list[_Request] = []
        self.dial = 0

    def _next(self, key: str) -> Reply:
        reply = self.next.pop(0) if self.next else Reply()
        self.played.append(reply)
        return reply


class _Gemini(_Played, ScriptedGemini):
    def answer(self, *, model: str, contents: Any, config: types.GenerateContentConfig) -> Any:
        stream = super().answer(model=model, contents=contents, config=config)
        declared = [
            types.FunctionDeclaration.from_callable_with_api_option(
                callable=t, use_json_schema=True
            ).model_dump(mode="json", exclude_none=True, by_alias=True)
            for t in config.tools or []
            if callable(t)
        ]
        items = copy.deepcopy(self.calls[-1].contents)
        self.asked.append(_Request(self.dial, self.calls[-1].system_instruction, items, declared))
        return stream

    @staticmethod
    def fields(brain: Any, name: str, fields: dict[str, Any]) -> dict[str, Any]:
        """The arguments as Gemini sends them: under the parameter's name."""
        method = next(t for t in brain.tools if t.__name__ == name)
        hints = typing.get_type_hints(method)
        parameters = [p for p in inspect.signature(method).parameters if p != "self"]
        if len(parameters) == 1:
            kind = hints[parameters[0]]
            if isinstance(kind, type) and issubclass(kind, BaseModel):
                return {parameters[0]: fields}
        return fields

    @staticmethod
    def results(item: types.Content) -> list[Any]:
        out: list[Any] = []
        for part in item.parts or []:
            if part.function_response is not None:
                response = part.function_response.response or {}
                out.append(response.get("result", response))
        return out

    @staticmethod
    def text(item: types.Content) -> str | None:
        """What a message that is not the model's says; ``None`` for the model's."""
        if item.role == "model":
            return None
        return "".join(
            (p.text or "")
            + (_picture(p.inline_data.mime_type, p.inline_data.data) if p.inline_data else "")
            for p in item.parts or []
        )


class _OpenAI(_Played, ScriptedOpenAI):
    def answer(self, request: dict[str, Any]) -> Any:
        stream = super().answer(request)
        kept = json.loads(json.dumps(self.requests[-1], default=_plain))
        declared = [t for t in kept.get("tools") or [] if t.get("type") == "function"]
        prompt = kept.get("instructions") or ""
        self.asked.append(_Request(self.dial, prompt, kept["input"], declared))
        return stream

    @staticmethod
    def fields(brain: Any, name: str, fields: dict[str, Any]) -> dict[str, Any]:
        return fields

    @staticmethod
    def results(item: Any) -> list[Any]:
        return [item["output"]] if item.get("type") == "function_call_output" else []

    @staticmethod
    def text(item: Any) -> str | None:
        if item.get("type") in ("function_call_output", "reasoning"):
            return ""
        if item.get("type") == "function_call" or item.get("role") == "assistant":
            return None
        content = item.get("content")
        if isinstance(content, str):
            return content
        return "".join(
            part.get("text", "") + (_from_url(part["image_url"]) if part.get("image_url") else "")
            for part in content or []
        )


def _picture(mime_type: str | None, data: bytes | None) -> str:
    """A picture in what the model reads. ``demotest`` writes the same: two pictures read
    alike only when their bytes are the same."""
    data = data or b""
    digest = hashlib.sha256(data).hexdigest()[:16]
    return f"[{mime_type or ''}, {len(data)} bytes, sha256 {digest}]"


def _from_url(url: str) -> str:
    header, found, encoded = url.partition(";base64,")
    if not found:
        return f"[{url}]"
    return _picture(header.removeprefix("data:"), base64.b64decode(encoded))


def _plain(value: Any) -> Any:
    return value.model_dump(mode="json", exclude_none=True)


def _read(model: Any, request: _Request) -> list[str]:
    """What a request says after the model's last word: the user's, and the brain's notes."""
    out: list[str] = []
    for item in reversed(request.items):
        text = model.text(item)
        if text is None:
            break
        if text:
            out.append(text)
    return out[::-1]


# ─── The other end of the socket ─────────────────────────────────────────────


class _HookDone(Action):
    """What the brain is made to send when a hook has returned: the wire has no frame
    for it, and the socket keeps order."""


@dataclass
class _Turn:
    spoken: list[str] = field(default_factory=list[str])
    shown: list[dict[str, Any]] = field(default_factory=list[dict[str, Any]])
    configured: list[dict[str, Any]] = field(default_factory=list[dict[str, Any]])
    ended: bool = False


class _Voqalize:
    """The runtime's side of one call. It answers a request at once, and plays every
    word of a unit before the next step."""

    def __init__(self, session_id: str, init: dict[str, Any]) -> None:
        self._id = session_id
        self._wire = WireSerializer()
        self._inbox: asyncio.Queue[bytes | None] = asyncio.Queue()
        self._init = init
        self._turn = 1
        self._now = _Turn()
        self._hooks = 0
        self._units: dict[int, str] = {}
        self._unheard: list[int] = []
        self._changed = asyncio.Event()

    # The brain's end.

    async def send(self, data: bytes) -> None:
        frame = await self._wire.deserialize(data)
        now = self._now
        match frame:
            case wire.SpeechStartFrame():
                now.spoken.append("")
                self._units[frame.speech_id] = ""
            case wire.SpeechChunkFrame():
                now.spoken[-1] += frame.text
                self._units[frame.speech_id] += frame.text
            case wire.SpeechEndFrame() | wire.SpeechCancelFrame():
                self._unheard.append(frame.speech_id)
                if isinstance(frame, wire.SpeechCancelFrame):
                    await self._finalize()
            case wire.ConfigureFrame():
                now.configured.append(_said(frame.config))
                await self._put(wire.ResponseFrame(request_id=frame.request_id, accepted=True))
            case wire.RTVIFrame() if frame.type == wire.RTVIType.UI_COMMAND:
                if frame.data["command"] == _HookDone.__voqal_action__:
                    self._hooks -= 1
                else:
                    turn = {"turn": frame.turn_id} if frame.turn_id else {}
                    now.shown.append(frame.data | turn)
            case wire.EndFrame():
                now.ended = True
            case wire.ErrorFrame():
                raise RuntimeError(f"the brain reported {frame.message}")
            case _:
                pass
        self._changed.set()

    async def recv(self) -> bytes:
        if (data := await self._inbox.get()) is None:
            raise ConnectionError("the socket dropped")
        return data

    def drop(self) -> None:
        self._inbox.put_nowait(None)

    # Voqalize's end.

    async def _put(self, frame: wire.Frame) -> None:
        self._inbox.put_nowait(await self._wire.serialize(frame))

    async def _finalize(self) -> None:
        for unit in self._unheard:
            self._hooks += 1
            await self._put(wire.FinalizeFrame(speech_id=unit, heard_text=self._units[unit]))
        self._unheard = []

    async def _settled(self) -> _Turn:
        """Everything up to where the brain has nothing left to do for this step."""

        async def hooks() -> None:
            while self._hooks:
                self._changed.clear()
                await self._changed.wait()
            # Work a hook left running, such as a configuration nobody waited for.
            for _ in range(50):
                await asyncio.sleep(0)

        await hooks()
        while self._unheard:
            await self._finalize()
            await hooks()
        done, self._now = self._now, _Turn()
        return done

    async def open(self) -> _Turn:
        self._hooks = 1
        await self._put(
            wire.SessionStartFrame(
                session_id=self._id,
                turn_id=1,
                init=self._init,
                wire_version=wire.WIRE_VERSION,
                capabilities=frozenset(wire.Capability),
            )
        )
        return await self._settled()

    async def play(self, ask: dict[str, Any]) -> _Turn:
        self._hooks += 1
        if "message" in ask:
            sent = ask["message"]
            await self._put(wire.RTVIFrame(type=wire.RTVIType(sent["type"]), data=sent["data"]))
            return await self._settled()
        self._turn += 1
        if "idle" in ask:
            silence = 10_000 * ask["idle"]
            await self._put(
                wire.UserIdleFrame(turn_id=self._turn, level=ask["idle"], idle_ms=silence)
            )
        else:
            await self._put(
                wire.UserMessageFrame(
                    turn_id=self._turn, text=ask["say"], language=ask.get("language", "")
                )
            )
        return await self._settled()


def _said(config: Any) -> dict[str, Any]:
    """The parts of a configuration that were set."""
    out: dict[str, Any] = {}
    for name, part in vars(config).items():
        if part is not None:
            values = {k: v for k, v in vars(part).items() if v is not None and v != ()}
            out[name] = {k: list(v) if isinstance(v, tuple) else v for k, v in values.items()}
    return out


def _watch(brain: Any) -> None:
    """Have ``brain`` say when each of its hooks has returned."""

    def speaking(hook: Callable[..., Any]) -> Callable[..., Any]:
        async def run(session: Any, stimulus: Any) -> Any:
            try:
                async for event in hook(session, stimulus):
                    yield event
            finally:
                session.dispatch(_HookDone())

        return run

    def plain(hook: Callable[..., Awaitable[Any]]) -> Callable[..., Awaitable[Any]]:
        async def run(session: Any, *stimulus: Any) -> Any:
            try:
                return await hook(session, *stimulus)
            finally:
                session.dispatch(_HookDone())

        return run

    for name in ("on_user_message", "on_user_idle"):
        setattr(brain, name, speaking(getattr(brain, name)))
    for name in ("on_rtvi", "on_finalize", "greet"):
        setattr(brain, name, plain(getattr(brain, name)))


# ─── One call ────────────────────────────────────────────────────────────────


def _reply(model: Any, brain: Any, reply: Reply) -> Reply:
    calls = tuple((name, model.fields(brain, name, fields)) for name, fields in reply.calls)
    return Reply(reply.text, calls, reply.chunks, 0.0, reply.error)


def _file_reply(reply: Reply) -> dict[str, Any]:
    out: dict[str, Any] = {}
    if reply.text:
        out["text"] = reply.text
    if reply.chunks:
        out["chunks"] = list(reply.chunks)
    if reply.calls:
        out["calls"] = [{"name": name, "args": fields} for name, fields in reply.calls]
    if reply.error is not None:
        out["error"] = reply.error
    return out


async def _play(build: Any, model: Any, asked: Call, session_id: str) -> dict[str, Any]:
    built: list[Any] = []

    def brain() -> Any:
        built.append(build(model))
        _watch(built[-1])
        return built[-1]

    def dial() -> tuple[_Voqalize, asyncio.Task[None]]:
        end = _Voqalize(session_id, asked.init)
        return end, asyncio.create_task(
            run_session(end, brain=brain, session_id=session_id, allow_unverified=True)
        )

    async def drop() -> None:
        end.drop()
        await asyncio.gather(session, return_exceptions=True)

    global _now
    _now = dt.datetime.fromisoformat(asked.at)
    end, session = dial()
    try:
        opening = await end.open()
        out: dict[str, Any] = {"now": asked.at} if asked.at != NOW else {}
        out |= {"init": asked.init, "opening": _file_turn(opening)}
        steps: list[dict[str, Any]] = []
        # Requests made by the end of a step, its calls, and the redials so far.
        counts: list[tuple[int, int, int]] = []
        prompt = None
        ended = opening.ended
        # The last step has the model read what the tools before it returned.
        for step in (*asked.steps, say("Goodbye.", Reply("Bye."))):
            if ended:
                if len(steps) < len(asked.steps):
                    raise SystemExit(f"the brain ended the call before {step.ask}")
                break
            before = len(model.asked)
            offered = {t.__name__ for t in built[-1].tools}
            if unknown := {n for r in step.replies for n, _ in r.calls} - offered:
                raise SystemExit(f"{step.ask}: no tool {unknown}; there are {offered}")
            model.played = []
            model.next = [_reply(model, built[-1], r) for r in step.replies]
            if "clock" in step.ask:
                _now = dt.datetime.fromisoformat(step.ask["clock"])
                turn = _Turn()
            elif "redial" in step.ask:
                await drop()
                model.dial += 1
                end, session = dial()
                turn = await end.open()
            else:
                turn = await end.play(step.ask)
            ended = turn.ended
            if model.next:
                raise SystemExit(f"{step.ask}: the model was not asked for {model.next}")
            played = [*step.replies, *model.played[len(step.replies) :]]
            entry = step.ask | {"replies": [_file_reply(r) for r in played]} | _file_turn(turn)
            if len(model.asked) > before:
                first = model.asked[before]
                entry["read"] = _read(model, first)
                if first.prompt != prompt:
                    entry["prompt"] = prompt = first.prompt
                if "declarations" not in out:
                    out["declarations"] = first.declarations
            steps.append(entry)
            counts.append((len(model.asked), sum(len(r.calls) for r in played), model.dial))
        for entry, (asked_by_then, calls, dialled) in zip(steps, counts, strict=True):
            if calls and asked_by_then < len(model.asked):
                reads = model.asked[asked_by_then]
                results = [r for item in reads.items for r in model.results(item)][-calls:]
                if not results and reads.dial > dialled:
                    continue  # a redial began the conversation again: no request says
                if len(results) != calls:
                    raise SystemExit(f"{entry}: {calls} calls and results {results}")
                entry["results"] = results
        return out | {"steps": steps}
    finally:
        await drop()
        _now = dt.datetime.fromisoformat(NOW)


def _file_turn(turn: _Turn) -> dict[str, Any]:
    """A turn without what did not happen in it."""
    return {k: v for k, v in vars(turn).items() if v}


# ─── The whole file ──────────────────────────────────────────────────────────


def _first(items: Sequence[Any]) -> Any:
    return items[0]


def _freeze() -> None:
    """``datetime.now`` and ``date.today`` answer ``_now`` in a demo's backend, and
    nowhere else. This is the parity bench's (demos/parity/host.py)."""
    real_datetime, real_date = dt.datetime, dt.date

    class Meta(type):
        def __instancecheck__(cls, instance: object) -> bool:
            return isinstance(instance, real_datetime if cls.__name__ == "datetime" else real_date)

    def frozen_now(tz: dt.tzinfo | None = None) -> dt.datetime:
        return _now.astimezone(tz) if tz else _now.astimezone(dt.UTC).replace(tzinfo=None)

    def new_datetime(_cls: type, *args: Any, **kwargs: Any) -> dt.datetime:
        return real_datetime(*args, **kwargs)

    def new_date(_cls: type, *args: Any, **kwargs: Any) -> dt.date:
        return real_date(*args, **kwargs)

    frozen = ModuleType("datetime")
    frozen.__dict__.update(vars(dt))
    frozen.__dict__["datetime"] = Meta(
        "datetime", (real_datetime,), {"now": staticmethod(frozen_now), "__new__": new_datetime}
    )
    frozen.__dict__["date"] = Meta(
        "date",
        (real_date,),
        {"today": staticmethod(lambda: frozen_now().date()), "__new__": new_date},
    )
    real_import = builtins.__import__

    def importer(
        name: str,
        globals: Mapping[str, object] | None = None,
        locals: Mapping[str, object] | None = None,
        fromlist: Sequence[str] | None = (),
        level: int = 0,
    ) -> ModuleType:
        backend = str((globals or {}).get("__name__", "")).startswith("voqalize_demos._loaded.")
        if name == "datetime" and backend:
            return frozen
        return real_import(name, globals, locals, fromlist, level)

    builtins.__import__ = importer


def _inputs(path: Path) -> ModuleType:
    spec = importlib.util.spec_from_file_location("inputs", path)
    assert spec is not None
    assert spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


async def _record(name: str, folder: Path) -> tuple[dict[str, Any], dict[str, list[Any]] | None]:
    backend = discovery._load_backend_package(name, DEMOS / name / "backend")
    inputs = _inputs(folder / "inputs.py")
    routes = (DEMOS / name / "backend" / "routes.py").read_text(encoding="utf-8")
    model = _OpenAI if "make_openai_brain_router" in routes else _Gemini
    calls: list[dict[str, Any]] = []
    for i, asked in enumerate(inputs.CALLS):
        try:
            async with asyncio.timeout(FAILSAFE_S):
                calls.append(await _play(backend.build, model(), asked, f"call {i}"))
        except TimeoutError:
            raise SystemExit(f"call {i} did not end") from None
        # Tools and prompt are long, and most calls begin with the same.
        if i and calls[i].get("declarations") == calls[0].get("declarations"):
            calls[i].pop("declarations", None)
    tables = inputs.tables() if hasattr(inputs, "tables") else {}
    provider = "openai" if model is _OpenAI else "gemini"
    edges = inputs.edges() if hasattr(inputs, "edges") else None
    return {"provider": provider, "now": NOW, "calls": calls, "tables": tables}, edges


def _one_a_line(edges: dict[str, list[Any]]) -> str:
    """The cases of edges(), each on a line of its own: short, and a diff says which."""
    tables: list[str] = []
    for name, cases in edges.items():
        # A lone surrogate is no text in JSON for Go, and NaN no number: ask neither.
        rows = ",\n".join(json.dumps(c, ensure_ascii=False, allow_nan=False) for c in cases)
        tables.append(f"{json.dumps(name)}: [\n{rows}\n]")
    return "{\n" + ",\n".join(tables) + "\n}\n"


def main() -> None:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("demo")
    parser.add_argument("--check", action="store_true", help="fail if the file would change")
    args = parser.parse_args()
    logger.remove()
    logger.add(sys.stderr, level="ERROR")
    random.choice = _first
    os.environ["TZ"] = "UTC"
    _freeze()
    defaults = Stage.__init__.__kwdefaults__
    assert defaults is not None
    defaults["clock"] = lambda: 1000.0  # a move nobody answers does not expire
    folder = DEMOS / args.demo / "backend-go" / "testdata"
    out, edges = asyncio.run(_record(args.demo, folder))
    text = json.dumps(out, ensure_ascii=False, indent=1, default=str) + "\n"
    files = {folder / "python.json": text}
    if edges is not None:
        files[folder / "edges.json"] = _one_a_line(edges)
    for path, text in files.items():
        if not args.check:
            path.write_text(text, encoding="utf-8")
        elif not path.is_file() or path.read_text(encoding="utf-8") != text:
            sys.exit(f"{path} is not what the Python brain answers now")


if __name__ == "__main__":
    # inputs.py imports this file by name, and must get the module that is running.
    sys.modules["pytable"] = sys.modules["__main__"]
    main()
