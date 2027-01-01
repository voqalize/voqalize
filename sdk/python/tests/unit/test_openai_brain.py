"""``OpenAIBrain``: the voice core on OpenAI's Responses API.

The voice behaviour itself — speech before a call, results filed for the next
request, heard truth, the leaked-call guard — is pinned once, against Gemini, in
``test_gemini_*``. These pin OpenAI's half: what a request carries, how the
stream is read, and how the context goes back in.
"""

from __future__ import annotations

from types import SimpleNamespace
from typing import Any, Literal

import pytest
from pydantic import BaseModel

from voqalize.sdk import Finalize, Speech, SpeechChunk, SpeechEnd, SpeechStart, UserMessage
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.voice import ToolChoice, needs_result_now

# ─── The API, scripted ────────────────────────────────────────────────────────


def _ev(type: str, **fields: Any) -> SimpleNamespace:
    return SimpleNamespace(type=type, **fields)


def _say(*pieces: str) -> list[SimpleNamespace]:
    return [_ev("response.output_text.delta", delta=p) for p in pieces]


def _message(index: int, *pieces: str) -> list[SimpleNamespace]:
    return [_ev("response.output_text.delta", delta=p, output_index=index) for p in pieces]


def _phased(index: int, phase: str, *pieces: str) -> list[SimpleNamespace]:
    item = SimpleNamespace(type="message", phase=phase)
    return [
        _ev("response.output_item.added", output_index=index, item=item),
        *_message(index, *pieces),
        _ev("response.output_item.done", output_index=index, item=item),
    ]


def _call(name: str, arguments: str = "{}", call_id: str = "c1") -> SimpleNamespace:
    item = SimpleNamespace(type="function_call", call_id=call_id, name=name, arguments=arguments)
    return _ev("response.output_item.done", item=item)


class _Reasoning(BaseModel):
    type: Literal["reasoning"] = "reasoning"
    id: str = "rs_1"
    summary: list[Any] = []
    encrypted_content: str = "opaque"
    status: str = "completed"


def _thought() -> SimpleNamespace:
    return _ev("response.output_item.done", item=_Reasoning())


def _done(
    input: int = 100, cached: int = 0, write: int = 0, output: int = 10, reasoning: int = 0
) -> SimpleNamespace:
    usage = SimpleNamespace(
        input_tokens=input,
        input_tokens_details=SimpleNamespace(cached_tokens=cached, cache_write_tokens=write),
        output_tokens=output,
        output_tokens_details=SimpleNamespace(reasoning_tokens=reasoning),
    )
    return _ev("response.completed", response=SimpleNamespace(usage=usage))


class _Stream:
    def __init__(self, events: list[SimpleNamespace]) -> None:
        self._events = events

    def __aiter__(self) -> Any:
        return self._gen()

    async def _gen(self) -> Any:
        for event in self._events:
            yield event


class _Responses:
    """Stands in for ``client.responses``: one scripted response per request."""

    def __init__(self, script: list[list[SimpleNamespace]]) -> None:
        self._script = list(script)
        self.requests: list[dict[str, Any]] = []

    async def create(self, **kwargs: Any) -> _Stream:
        # Copied as the API serialises it: the brain goes on editing its context.
        import copy

        self.requests.append(copy.deepcopy(kwargs))
        return _Stream(self._script.pop(0))


class _Client:
    def __init__(self, script: list[list[SimpleNamespace]]) -> None:
        self.responses = _Responses(script)


# ─── A brain ──────────────────────────────────────────────────────────────────


class _Section(BaseModel):
    """Which section to open."""

    section: Literal["pricing", "security"]


class _Guide(OpenAIBrain):
    def __init__(self, client: Any, **kwargs: Any) -> None:
        super().__init__(client=client, system_instruction="be brief", model="gpt-x", **kwargs)
        self.ran: list[str] = []

    @property
    def tools(self) -> list[Any]:
        return [self.open_section, self.where]

    async def open_section(self, args: _Section) -> str:
        """Open a section."""
        self.ran.append(f"open:{args.section}")
        return "ok"

    @needs_result_now
    async def where(self) -> str:
        """Where they are."""
        self.ran.append("where")
        return "on pricing"


class _Session:
    can_report_steps = False


async def _drain(brain: _Guide, text: str = "hello") -> list[Speech]:
    return [ev async for ev in brain.on_user_message(_Session(), UserMessage(text))]  # pyright: ignore[reportArgumentType]


def _shape(events: list[Speech]) -> list[str]:
    out: list[str] = []
    for ev in events:
        if isinstance(ev, SpeechStart):
            out.append("[")
        elif isinstance(ev, SpeechEnd):
            out.append("]")
        elif isinstance(ev, SpeechChunk):
            out.append(ev.text)
    return out


# ─── The request ──────────────────────────────────────────────────────────────


async def test_the_request_keeps_the_conversation_here() -> None:
    client = _Client([[*_say("Hi."), _done()]])
    brain = _Guide(client, reasoning="low")
    await _drain(brain)

    [req] = client.responses.requests
    assert req["store"] is False
    assert "previous_response_id" not in req
    assert req["instructions"] == "be brief"
    assert req["reasoning"] == {"effort": "low"}
    assert req["include"] == ["reasoning.encrypted_content"]
    assert req["input"] == [{"role": "user", "content": "hello"}]
    assert req["tool_choice"] == "auto"


async def test_a_model_parameter_is_declared_flat() -> None:
    client = _Client([[*_say("Hi."), _done()]])
    await _drain(_Guide(client))

    tools = {t["name"]: t for t in client.responses.requests[0]["tools"]}
    assert tools["open_section"]["description"] == "Open a section."
    params = tools["open_section"]["parameters"]
    assert params["properties"]["section"]["enum"] == ["pricing", "security"]
    assert params["required"] == ["section"]
    assert tools["where"]["parameters"]["properties"] == {}


async def test_no_reasoning_setting_sends_none() -> None:
    client = _Client([[*_say("Hi."), _done()]])
    await _drain(_Guide(client))
    assert "reasoning" not in client.responses.requests[0]
    assert "include" not in client.responses.requests[0]


async def test_options_reach_every_request() -> None:
    client = _Client([[*_say("Hi."), _done()]])
    await _drain(_Guide(client, options={"prompt_cache_key": "emily"}))
    assert client.responses.requests[0]["prompt_cache_key"] == "emily"


async def test_tool_choice_maps_to_the_api() -> None:
    client = _Client(
        [[*_say("Ok."), _done()], [_call("open_section", '{"section": "pricing"}'), _done()]]
    )
    brain = _Guide(client)
    session: Any = _Session()
    _ = [e async for e in brain.respond_with(session, tools=ToolChoice.NONE)]
    _ = [e async for e in brain.respond_with(session, tools=ToolChoice.only("open_section"))]

    first, second = client.responses.requests
    assert first["tool_choice"] == "none"
    assert second["tool_choice"] == {"type": "function", "name": "open_section"}


# ─── The stream and the context ───────────────────────────────────────────────


async def test_speech_goes_out_before_the_call_and_the_result_is_filed() -> None:
    client = _Client(
        [[*_say("Opening ", "it now."), _call("open_section", '{"section": "pricing"}'), _done()]]
    )
    brain = _Guide(client)
    events = await _drain(brain)

    assert _shape(events) == ["[", "Opening ", "it now.", "]"]
    assert brain.ran == ["open:pricing"]
    # One request: the result waits for the user's next message.
    assert len(client.responses.requests) == 1
    roles = [t.role for t in brain._history]  # pyright: ignore[reportPrivateUsage]
    assert roles == ["user", "model", "results"]


async def test_the_context_goes_back_in_as_responses_items() -> None:
    client = _Client(
        [
            [
                _thought(),
                *_say("Opening it."),
                _call("open_section", '{"section": "pricing"}'),
                _done(),
            ],
            [*_say("Sure."), _done()],
        ]
    )
    brain = _Guide(client)
    events = await _drain(brain)
    await brain.on_finalize(_Session(), Finalize(1, "Opening it.", "Opening it."))  # pyright: ignore[reportArgumentType]
    del events
    await _drain(brain, "thanks")

    second = client.responses.requests[1]["input"]
    assert second[0] == {"role": "user", "content": "hello"}
    assert second[1]["type"] == "reasoning"
    assert second[1]["encrypted_content"] == "opaque"
    assert "status" not in second[1]
    assert second[2] == {"role": "assistant", "content": "Opening it."}
    assert second[3] == {
        "type": "function_call",
        "call_id": "c1",
        "name": "open_section",
        "arguments": '{"section": "pricing"}',
    }
    assert second[4]["type"] == "function_call_output"
    assert second[4]["call_id"] == "c1"
    assert '"result":"ok"' in second[4]["output"]
    assert second[5] == {"role": "user", "content": "thanks"}


async def test_heard_truth_cuts_the_reply_and_drops_reasoning_left_with_nothing() -> None:
    client = _Client(
        [[_thought(), *_say("One. ", "Two. ", "Three."), _done()], [*_say("Ok."), _done()]]
    )
    brain = _Guide(client)
    await _drain(brain)
    # The user heard nothing of it: the words leave, and the reasoning that
    # produced them goes too, since the API refuses reasoning that precedes nothing.
    await brain.on_finalize(_Session(), Finalize(1, "", "One. Two. Three."))  # pyright: ignore[reportArgumentType]
    await _drain(brain, "again")

    assert client.responses.requests[1]["input"] == [
        {"role": "user", "content": "hello"},
        {"role": "user", "content": "again"},
    ]


async def test_heard_truth_keeps_the_heard_prefix() -> None:
    client = _Client([[*_say("One. ", "Two. ", "Three."), _done()], [*_say("Ok."), _done()]])
    brain = _Guide(client)
    await _drain(brain)
    await brain.on_finalize(_Session(), Finalize(1, "One. Tw", "One. Two. Three."))  # pyright: ignore[reportArgumentType]
    await _drain(brain, "again")

    assert client.responses.requests[1]["input"][1] == {"role": "assistant", "content": "One. Tw"}


async def test_a_marked_tool_asks_again_with_its_result() -> None:
    client = _Client([[_call("where"), _done()], [*_say("You are on pricing."), _done()]])
    brain = _Guide(client)
    events = await _drain(brain)

    assert brain.ran == ["where"]
    assert _shape(events) == ["[", "You are on pricing.", "]"]
    second = client.responses.requests[1]["input"]
    assert second[-1]["type"] == "function_call_output"
    assert "on pricing" in second[-1]["output"]


async def test_bad_arguments_go_back_to_the_model_as_an_error() -> None:
    client = _Client([[_call("open_section", '{"section": "nowhere"}'), _done()]])
    brain = _Guide(client)
    await _drain(brain)

    assert brain.ran == []
    results = brain._history[-1]  # pyright: ignore[reportPrivateUsage]
    assert '"error"' in results.parts[0]["output"]


async def test_a_refusal_is_spoken() -> None:
    client = _Client([[_ev("response.refusal.delta", delta="I can't help with that."), _done()]])
    assert _shape(await _drain(_Guide(client))) == ["[", "I can't help with that.", "]"]


async def test_usage_counts_reasoning_apart_from_output() -> None:
    from voqalize.sdk.openai import _usage  # pyright: ignore[reportPrivateUsage]

    usage = _usage(
        _done(input=5000, cached=4096, write=900, output=60, reasoning=20).response.usage
    )
    assert usage is not None
    assert (usage.input, usage.cached_input, usage.cache_write) == (5000, 4096, 900)
    assert (usage.output, usage.reasoning) == (40, 20)


async def test_a_failed_response_raises() -> None:
    failed = _ev("response.failed", response=SimpleNamespace(error="server_error"))
    client = _Client([[failed]])
    with pytest.raises(RuntimeError, match="server_error"):
        await _drain(_Guide(client))


# ─── One response, several messages ───────────────────────────────────────────

_COMMENTARY, _FINAL = "commentary", "final_answer"
_PRICING = _call("open_section", '{"section": "pricing"}')


@pytest.mark.parametrize(
    ("items", "spoken"),
    [
        pytest.param(
            [*_phased(0, _COMMENTARY, "It is ", "ten."), *_phased(1, _FINAL, "It is ten.")],
            "[It is ten.]",
            id="the same answer twice",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "Which city?"), *_phased(1, _FINAL, "I need a city.")],
            "[I need a city.]",
            id="an answer in other words",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "Which city?"), *_phased(1, _FINAL)],
            "[Which city?]",
            id="an empty answer",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "Which city?"), *_phased(1, _FINAL, " ", "\n")],
            "[Which city?]",
            id="a blank answer",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "Which city?"), *_phased(1, _FINAL, "\n", "In Pune.")],
            "[In Pune.]",
            id="an answer that opens with a blank",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "Which ", "city?")],
            "[Which city?]",
            id="commentary alone",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "One."), *_phased(1, _COMMENTARY, "Two.")],
            "[Two.]",
            id="commentary twice",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "One."), *_phased(1, _COMMENTARY)],
            "[One.]",
            id="empty commentary after commentary",
        ),
        pytest.param(
            [*_phased(0, _FINAL, "It is ten."), *_phased(1, _COMMENTARY, "It is ten.")],
            "[It is ten.]",
            id="commentary after the answer",
        ),
        pytest.param(
            [*_phased(0, _FINAL, "It is ten."), *_phased(1, _FINAL, "Or eleven.")],
            "[It is ten. Or eleven.]",
            id="two answers",
        ),
        pytest.param(
            [*_message(0, "It is ten."), *_message(1, "Or ", "eleven.")],
            "[It is ten. Or eleven.]",
            id="no labels",
        ),
        pytest.param(
            [*_message(0, "It is ten."), *_message(1, " Or eleven.")],
            "[It is ten. Or eleven.]",
            id="no labels, and a space of its own",
        ),
        pytest.param(
            [*_phased(0, _COMMENTARY, "One."), *_message(1, "Two.")],
            "[Two.]",
            id="commentary, then no label",
        ),
    ],
)
async def test_which_messages_of_a_response_are_spoken(
    items: list[SimpleNamespace], spoken: str
) -> None:
    brain = _Guide(_Client([[*items, _done()]]))
    assert "".join(_shape(await _drain(brain))) == spoken
    # The context holds what was spoken, and nothing that was left out.
    [_, reply] = brain._history  # pyright: ignore[reportPrivateUsage]
    assert reply.text == spoken[1:-1]


@pytest.mark.parametrize("end", [[_done()], []], ids=["ended", "no final event"])
async def test_a_line_ahead_of_a_call_goes_out_ahead_of_it(end: list[SimpleNamespace]) -> None:
    brain = _Guide(_Client([[*_phased(0, _COMMENTARY, "Opening it."), _PRICING, *end]]))
    ran_at: list[int] = []
    async for event in brain.on_user_message(_Session(), UserMessage("hi")):  # pyright: ignore[reportArgumentType]
        if isinstance(event, SpeechChunk):
            assert event.text == "Opening it."
            ran_at.append(len(brain.ran))
    assert ran_at == [0]
    assert brain.ran == ["open:pricing"]


async def test_an_answer_after_a_call_replaces_the_line_ahead_of_it() -> None:
    script = [
        _thought(),
        *_phased(1, _COMMENTARY, "It is ten."),
        _PRICING,
        *_phased(3, _FINAL, "It is ten."),
        _done(),
    ]
    client = _Client([script, [*_say("Bye."), _done()]])
    brain = _Guide(client)
    assert "".join(_shape(await _drain(brain))) == "[It is ten.]"
    assert brain.ran == ["open:pricing"]
    await _drain(brain)
    sent = client.responses.requests[-1]["input"]
    assert [i.get("type", i.get("role")) for i in sent] == [
        "user",
        "reasoning",
        "function_call",
        "assistant",
        "function_call_output",
        "user",
    ]
    assert sent[3] == {"role": "assistant", "content": "It is ten.", "phase": _FINAL}


async def test_an_answer_is_not_held() -> None:
    """Each piece goes out before the next is read, labelled as the answer or not
    labelled at all; commentary waits for the end."""

    async def read_before_first_word(items: list[SimpleNamespace]) -> int:
        read = 0

        class _Counted(_Stream):
            async def _gen(self) -> Any:
                nonlocal read
                for event in self._events:
                    read += event.type == "response.output_text.delta"
                    yield event

        client = _Client([])

        async def create(**_: Any) -> _Stream:
            return _Counted([*items, _done()])

        client.responses.create = create
        async for event in _Guide(client).on_user_message(_Session(), UserMessage("hi")):  # pyright: ignore[reportArgumentType]
            if isinstance(event, SpeechChunk):
                return read
        raise AssertionError("nothing was said")

    pieces = ("It is ten. ", "Shall I book it? ", "It takes a minute.")
    assert await read_before_first_word(_phased(0, _FINAL, *pieces)) == 1
    assert await read_before_first_word(_say(*pieces)) == 1
    assert await read_before_first_word(_phased(0, _COMMENTARY, *pieces)) == len(pieces)


async def test_commentary_of_a_response_that_failed_is_not_spoken() -> None:
    failed = _ev("response.failed", response=SimpleNamespace(error="server_error"))
    brain = _Guide(_Client([[*_phased(0, _COMMENTARY, "Opening it."), _PRICING, failed]]))
    said: list[Speech] = []
    with pytest.raises(RuntimeError, match="server_error"):
        async for event in brain.on_user_message(_Session(), UserMessage("hi")):  # pyright: ignore[reportArgumentType]
            said.append(event)
    assert said == []
    assert brain.ran == []


async def test_what_a_message_was_goes_back_with_it() -> None:
    """OpenAI asks for ``phase`` back on every message it put one on."""
    client = _Client(
        [
            [
                *_phased(0, "commentary", "Let me look."),
                _call("open_section", '{"section": "pricing"}'),
                _done(),
            ],
            [*_phased(0, "final_answer", "Here."), _done()],
            [*_say("Bye."), _done()],
        ]
    )
    brain = _Guide(client)
    await _drain(brain)
    await _drain(brain)
    await _drain(brain)
    said = [i for i in client.responses.requests[-1]["input"] if i.get("role") == "assistant"]
    assert [(m["content"], m.get("phase")) for m in said] == [
        ("Let me look.", "commentary"),
        ("Here.", "final_answer"),
    ]
