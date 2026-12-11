---
title: Use another agent framework
description: Give an existing agent a voice by calling its streamed runner from on_user_message; history must be what the user heard, and tools must return in 20 ms.
---

Your existing agent becomes the body of `Brain.on_user_message`: feed it the
user's finished text, stream its text back as speech units, and record what the
user heard. Your model, prompts, tools, retrieval and memory stay where they are.
What changes: history, tool speed, language and openers.

## The port: the OpenAI Agents SDK

The OpenAI Agents SDK (`openai-agents`) streams a run with `Runner.run_streamed`.
Its `stream_events()` yields raw model events, whose text deltas are
`ResponseTextDeltaEvent`, and run-item events, one of which is `tool_called`. A
text delta becomes a `SpeechChunk`; a tool call closes the unit, so the next text
opens a new one.

```python
from collections import deque

from agents import Agent, Runner, function_tool
from openai.types.responses import ResponseTextDeltaEvent

from voqalize.sdk import Brain, Finalize, SpeechChunk, SpeechEnd, SpeechStart


@function_tool
async def order_status(order_id: str) -> str:
    """Look up an order. Returns at once from a prefetched copy."""
    return "Your order shipped yesterday."


AGENT = Agent(
    name="Support",
    instructions="You are a support agent on a phone call. Answer in one or two short sentences.",
    model="gpt-6.1-terra",
    tools=[order_status],
)


class PortedBrain(Brain):
    def __init__(self) -> None:
        self.history: list[dict] = []   # what the user heard, nothing else
        self._open: deque[dict] = deque()  # entries awaiting their finalize

    async def greet(self, session):
        line = "Hi, this is support. How can I help?"
        entry = {"role": "assistant", "content": line}
        self.history.append(entry)
        self._open.append(entry)
        return line

    async def on_user_message(self, session, msg):
        self.history.append({"role": "user", "content": msg.text})
        agent = AGENT.clone(
            instructions=f"{AGENT.instructions} The caller's language is {msg.language or 'unknown'}; reply in it."
        )
        result = Runner.run_streamed(agent, input=list(self.history))
        entry = None
        async for event in result.stream_events():
            if event.type == "raw_response_event" and isinstance(
                event.data, ResponseTextDeltaEvent
            ):
                if entry is None:
                    entry = {"role": "assistant", "content": ""}
                    self.history.append(entry)
                    self._open.append(entry)
                    yield SpeechStart()
                yield SpeechChunk(event.data.delta)
            elif event.type == "run_item_stream_event" and event.name == "tool_called":
                if entry is not None:
                    yield SpeechEnd()
                    entry = None
        if entry is not None:
            yield SpeechEnd()

    async def on_finalize(self, session, fin: Finalize):
        entry = self._open.popleft()
        if fin.heard:
            entry["content"] = fin.heard
        else:
            self.history = [h for h in self.history if h is not entry]
```

- **`msg.text`** is one committed user turn. **`msg.language`** is the tag the
  recognizer heard it in; the port passes it to the model, because the Agents SDK
  does not know the call's language.
- **`SpeechStart` / `SpeechChunk` / `SpeechEnd`** are one speech unit: the stretch
  the user can cut into, and the grain Voqalize reports what was heard against.
  The unit opens on the first piece of text, so a step that only calls a tool
  opens nothing ([Speaking](/build/brain/speaking/#a-turn-can-be-several-units)).
- **The class, not an instance, is what you host.** The SDK constructs one per
  session, so the history list built in `__init__` belongs to that call. Per-user
  setup goes in `on_session_start`, which reads `session.init` before the greeting
  ([Context and history](/build/brain/context/)).
- **History is a list you keep.** The port sends it as `input` on each run and does
  not use `result.to_input_list()`, which would carry what the model generated
  rather than what the user heard.

Other frameworks map the same way: whatever streams text pieces becomes the loop
in `on_user_message`, and whatever the framework appends to its own history
becomes the part you replace. Host it like any other brain:
[Deploy the brain](/build/hosting/).

## What has to change

**History is what the user heard.** Your framework appends the assistant message
from what the model returned. A user can interrupt mid-word, so that is the wrong
record for a call ([History is what the user heard](/rules/history-is-heard/)).

- Keep your own list, as the port does, and turn off the framework's append.
- Set each entry to `fin.heard` when its finalize arrives.
- Drop a unit with `heard == ""`. It reached nobody.
- Record the greeting. `greet` returns a string your framework never saw; its
  finalize arrives first.
- Keep the conversation in your process. A conversation stored on the model
  provider's server cannot be told the user heard half a sentence.

[Transcripts and heard truth](/build/brain/transcripts/) has the ordering rules.

**Tools return within 20 ms.** A tool runs while the user waits on a silent line.
The SDK measures this on its shipped model brains; a ported loop is not measured,
but the clock is the same. Prefetch in `on_session_start`, and start slow work in
its own task and return at once ([Tools return in 20 ms](/rules/tool-budget/)). A
chat agent that awaits a ticketing API inside a tool will leave dead air.

**Language is yours to carry.** Voqalize may switch the call's language, and your
framework does not hear about it. Read `msg.language` each turn and pass it into
the instructions, as the port does.

**Drop your openers.** Voqalize acknowledges the turn with a line matched to the
question ("Let me check."), so do not port your own "Let me check" or "Sure, one
moment". Start with the answer ([Start with substance](/rules/start-with-substance/)).
A brain that writes its own openers turns the acknowledgement off.

Tool calls themselves stay ordinary function calls in your process: no tool
crosses to Voqalize, because the boundary is text. Say what you are doing in the
same reply as the call ([Speak with every action](/rules/speak-with-the-action/)).

## Or start from a shipped model brain

If your agent is a prompt, a model and a list of tools, subclassing a shipped
model brain is a shorter port than wrapping your loop. Each one runs speech,
tools, heard truth and the greeting for you:

| Class | Install | Speaks to |
|---|---|---|
| `GeminiBrain` | `pip install "voqalize-agent-sdk[gemini]==0.18.0"` | Gemini's `generate_content` |
| `OpenAIBrain` | `pip install "voqalize-agent-sdk[openai]==0.18.0"` | OpenAI's Responses API |
| `LiteLLMBrain` | `pip install "voqalize-agent-sdk[litellm]==0.18.0"` | Any model LiteLLM reaches |

Constructors are in [the shipped adapters](/reference/brain/#the-shipped-adapters);
tools are in [Tools](/build/brain/tools/). There is no adapter for a framework that
owns its own loop (ADK, LangGraph, the OpenAI Agents SDK): use the port above.

## Report what a turn did

The shipped model brains report every model request and tool to Voqalize as a
`TurnStep`, and the call record shows them as a timeline beside the turn. A ported
brain runs its own loop, so it reports its own: one step per model request, when
the request ends. Take the token counts from whatever your framework reports.

```python
import time

from voqalize.sdk import Session, TurnStep


def report_model_step(
    session: Session, started: float, input_tokens: int, output_tokens: int
) -> None:
    """Call when a model request ends; `started` is a time.monotonic() reading."""
    if session.can_report_steps:
        session.report_step(
            TurnStep(
                kind="model",
                name="gpt-6.1-terra",
                provider="openai",
                duration_ms=round((time.monotonic() - started) * 1000),
                counts={"input_tokens": input_tokens, "output_tokens": output_tokens},
            )
        )
```

It never blocks and nothing comes back. Steps carry facts, never content: no
prompt, arguments or results. Leave out a count you do not have rather than
writing `0`. Report a tool or a database query the same way, with
`kind="tool"` or your own word. Fields: [`report_step`](/reference/brain/#methods).

## Rewrite the prompt for voice

A chat prompt can afford a lookup, because the reader watches a spinner. Spoken,
the same two seconds are silence, and nothing can be scrolled back. That is a
design problem, not an SDK one: start with
[Prompt design for voice](/design/#prompt-design-for-voice).

## Read next

- [Transcripts and heard truth](/build/brain/transcripts/): the history rule in full.
- [Test the brain](/build/testing/): prove the port without a microphone.
- [Deploy the brain](/build/hosting/): a route Voqalize dials, or Cortex for local development.
