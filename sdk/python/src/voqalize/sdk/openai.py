"""An OpenAI-backed Brain: the voice core, speaking to OpenAI's Responses API.

    from openai import AsyncOpenAI
    from voqalize.sdk.openai import OpenAIBrain

    class Concierge(OpenAIBrain):
        def __init__(self) -> None:
            super().__init__(
                client=AsyncOpenAI(),
                system_instruction="You are …",
                model="gpt-6-sol",
                reasoning="low",
            )

        async def greet(self, session):
            return "Hi! What can I do for you?"

        @property
        def tools(self):
            return [self.open_booking]

        async def open_booking(self, args: OpenBooking) -> str:
            "Put the booking form on screen."
            self.session.dispatch(args)
            return "ok"

Install with ``pip install voqalize-agent-sdk[openai]``. Nothing in
``voqalize.sdk`` imports this module, so the core SDK stays free of ``openai``.

The turn — speech first, tools mid-sentence, results filed for the next request
unless :func:`~voqalize.sdk.voice.needs_result_now`, history cut to what was
heard, a :class:`~voqalize.sdk.TurnStep` per request and per tool — is the voice core's
(:mod:`voqalize.sdk.voice`) and is the same on every model. This module is only
OpenAI's half:

- **The conversation stays in this process.** Every request sends the whole
  context with ``store=False`` and no ``previous_response_id``: a conversation
  kept on OpenAI's side cannot be told that the user heard only half of the last
  sentence. Reasoning items come back encrypted and go back in as they came, so a
  reasoning model keeps its thread across a tool call.
- **Tools are declared from their signatures.** One pydantic model parameter is
  declared flat — the model fills its fields directly — and validated by that
  model before the tool runs; plain parameters work too.
- **One response speaks one answer.** What OpenAI labels ``commentary`` is spoken
  only when no other message follows it in the response, so an answer written
  twice is heard once. The label goes back with the message on later requests.
- **Reasoning** is ``reasoning="none" | "low" | "medium" | "high"``, as the model
  takes it. On a voice turn every reasoning token is silence the user sits
  through, so start low and measure.
"""

from __future__ import annotations

from collections.abc import AsyncIterator, Mapping
from typing import Any

from loguru import logger
from openai import AsyncOpenAI

from ._portable import PortableBrain, Request, Turn
from .voice import TOOL_BUDGET_MS, ModelChunk, ModelPart, ModelUsage, ToolChoice, needs_result_now

__all__ = ["TOOL_BUDGET_MS", "OpenAIBrain", "needs_result_now"]


class OpenAIBrain(PortableBrain):
    """Base for an OpenAI-backed brain. Override the prompt, the greeting and
    :attr:`~voqalize.sdk.voice.VoiceCore.tools`; the turn shape, the tool loop and
    the context come from the voice core.

    ``reasoning`` is the model's reasoning effort, or ``None`` for its default.
    ``options`` are passed to every ``responses.create`` call as they are — a
    ``prompt_cache_key``, a ``service_tier``, a ``max_output_tokens`` — for what
    this class does not name. ``max_tool_hops`` and ``report_steps`` are the voice
    core's."""

    provider = "openai"

    def __init__(
        self,
        *,
        client: AsyncOpenAI,
        system_instruction: str,
        model: str,
        reasoning: str | None = None,
        options: Mapping[str, Any] | None = None,
        max_tool_hops: int = 6,
        report_steps: bool = True,
    ) -> None:
        super().__init__(
            model=model,
            system_instruction=system_instruction,
            max_tool_hops=max_tool_hops,
            report_steps=report_steps,
        )
        self._client = client
        self._reasoning = reasoning
        self._options = dict(options or {})

    def _arguments(self, contents: list[Turn], request: Request) -> dict[str, Any]:
        """One ``responses.create`` call's arguments."""
        kwargs: dict[str, Any] = {
            "model": self._model,
            "instructions": self._system_instruction,
            "input": _input(contents),
            "stream": True,
            "store": False,
            **self._options,
        }
        if request.tools:
            kwargs["tools"] = [
                {
                    "type": "function",
                    "name": t.name,
                    "description": t.description,
                    "parameters": t.parameters,
                    "strict": False,
                }
                for t in request.tools
            ]
            kwargs["tool_choice"] = _choice(request.choice)
        if self._reasoning is not None:
            kwargs["reasoning"] = {"effort": self._reasoning}
            # Kept out of OpenAI's storage, the reasoning has to travel with the
            # context, and this is how it comes back to us to send.
            kwargs["include"] = ["reasoning.encrypted_content"]
        return kwargs

    async def _model_stream(
        self, contents: list[Turn], request: Request
    ) -> AsyncIterator[ModelChunk]:
        stream = await self._client.responses.create(**self._arguments(contents, request))
        response = _Response()
        async for event in stream:
            match event.type:
                case "response.output_item.added":
                    item = event.item  # pyright: ignore[reportAttributeAccessIssue]
                    if item.type == "message":
                        response.opened(event.output_index, getattr(item, "phase", None))  # pyright: ignore[reportAttributeAccessIssue]
                case "response.output_text.delta" | "response.refusal.delta":
                    index = getattr(event, "output_index", 0)
                    for chunk in response.text(index, event.delta):  # pyright: ignore[reportAttributeAccessIssue]
                        yield chunk
                case "response.output_item.done":
                    item = event.item  # pyright: ignore[reportAttributeAccessIssue]
                    if item.type == "function_call":
                        call = {
                            "type": "function_call",
                            "call_id": item.call_id,
                            "name": item.name,
                            "arguments": item.arguments,
                        }
                        part = ModelPart("call", call, call=call)
                    elif item.type == "reasoning":
                        raw: dict[str, Any] = item.model_dump(exclude_none=True, mode="json")
                        raw.pop("status", None)
                        part = ModelPart("thought", raw)
                    else:
                        continue
                    for chunk in response.other(ModelChunk([part])):
                        yield chunk
                case "response.completed" | "response.incomplete":
                    for chunk in response.ended():
                        yield chunk
                    usage = event.response.usage  # pyright: ignore[reportAttributeAccessIssue]
                    yield ModelChunk(finished=True, usage=_usage(usage))
                case "response.failed":
                    error = event.response.error  # pyright: ignore[reportAttributeAccessIssue]
                    raise RuntimeError(f"OpenAI response failed: {error}")
                case "error":
                    raise RuntimeError(f"OpenAI stream error: {event.message}")  # pyright: ignore[reportAttributeAccessIssue]
                case _:
                    pass
        # A server that ends its stream without a final event.
        for chunk in response.ended():
            yield chunk


class _Response:
    """Which words of one response are spoken.

    A response can hold more than one message, and OpenAI labels each with a
    ``phase``: ``commentary`` on the way to the answer, ``final_answer`` for the
    answer. gpt-6-luna often writes its answer as both, in the same words or
    nearly, and a caller who is read every message hears it twice. So commentary
    is spoken only when no other message follows it in the response.

    That is known at the first word of the next message or when the response ends,
    so commentary waits until then, and the calls after it wait with it: a line
    said ahead of a call goes out ahead of it. The wait is short, because a call
    is written in a tenth of a second or so. An answer never waits, and neither
    does a message with no label, from a model or a server that gives none."""

    def __init__(self) -> None:
        self._phases: dict[int, str | None] = {}
        #: Commentary nobody has heard, and everything that came after it.
        self._held: list[ModelChunk] = []
        #: The message whose commentary is held, and the last one that was spoken.
        self._holding: int | None = None
        self._spoken: int | None = None

    def opened(self, index: int, phase: str | None) -> None:
        """A message begins at ``index``."""
        self._phases[index] = phase

    def text(self, index: int, delta: str) -> list[ModelChunk]:
        """What to pass on now that ``delta`` has come for the message at ``index``."""
        phase = self._phases.get(index)
        if not delta or (phase == "commentary" and self._spoken is not None):
            return []
        out: list[ModelChunk] = []
        if self._holding not in (None, index):
            # A message with no words in it replaces nothing.
            if not delta.strip():
                return []
            logger.debug("openai: left out commentary; another message followed it")
            out = [c for c in self._held if c.parts[0].kind != "text"]
            self._held, self._holding = [], None
        if phase == "commentary":
            self._holding = index
            self._held.append(_said(delta, phase))
            return out
        if self._spoken not in (None, index) and not delta[0].isspace():
            # Two messages arrive with nothing between them, and are one speech.
            delta = " " + delta
        self._spoken = index
        return [*out, _said(delta, phase)]

    def other(self, chunk: ModelChunk) -> list[ModelChunk]:
        """What to pass on now that a call or a reasoning item has come."""
        if self._holding is None:
            return [chunk]
        self._held.append(chunk)
        return []

    def ended(self) -> list[ModelChunk]:
        """What was still held when the response ended."""
        held, self._held, self._holding = self._held, [], None
        return held


def _said(text: str, phase: str | None) -> ModelChunk:
    part = {"type": "text", "text": text}
    if phase is not None:
        part["phase"] = phase
    return ModelChunk([ModelPart("text", part, text=text)])


def _choice(choice: ToolChoice) -> Any:
    match choice.mode:
        case "none":
            return "none"
        case "only":
            return {"type": "function", "name": choice.name}
        case _:
            return "auto"


def _input(contents: list[Turn]) -> list[dict[str, Any]]:
    """The context as Responses API input items.

    A model turn's text pieces become one assistant message per run of text, in
    place among its calls. A reasoning item goes back only ahead of something it
    produced: one whose words were all cut by a barge-in has nothing after it, and
    the API refuses reasoning that precedes nothing."""
    items: list[dict[str, Any]] = []
    for turn in contents:
        if turn.role == "user":
            items.append({"role": "user", "content": turn.text})
            continue
        if turn.role == "results":
            items.extend(
                {"type": "function_call_output", "call_id": p["call_id"], "output": p["output"]}
                for p in turn.parts
            )
            continue
        words: list[str] = []
        phase: str | None = None
        for i, part in enumerate(turn.parts):
            kind = part.get("type")
            if words and (kind != "text" or part.get("phase") != phase):
                items.append(_message(words, phase))
                words = []
            if kind == "text":
                words.append(part["text"])
                phase = part.get("phase")
            elif kind == "reasoning":
                if any(p.get("type") != "reasoning" for p in turn.parts[i + 1 :]):
                    items.append(part)
            elif kind == "function_call":
                items.append(
                    {
                        "type": "function_call",
                        "call_id": part["call_id"],
                        "name": part["name"],
                        "arguments": part["arguments"],
                    }
                )
        if words:
            items.append(_message(words, phase))
    return items


def _message(words: list[str], phase: str | None) -> dict[str, Any]:
    """An assistant message, under the ``phase`` OpenAI gave it: a line said ahead
    of a call that comes back without one can be read as a finished answer."""
    message: dict[str, Any] = {"role": "assistant", "content": "".join(words)}
    if phase is not None:
        message["phase"] = phase
    return message


def _usage(usage: Any) -> ModelUsage | None:
    """OpenAI's counts in the voice core's names. ``output_tokens`` includes the
    reasoning, which is counted apart here."""
    if usage is None:
        return None
    reasoning = getattr(usage.output_tokens_details, "reasoning_tokens", None)
    details = usage.input_tokens_details
    return ModelUsage(
        input=usage.input_tokens,
        cached_input=getattr(details, "cached_tokens", None),
        cache_write=getattr(details, "cache_write_tokens", None),
        output=None if usage.output_tokens is None else usage.output_tokens - (reasoning or 0),
        reasoning=reasoning,
    )
