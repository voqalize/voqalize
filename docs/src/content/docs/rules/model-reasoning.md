---
title: Reasoning changes what the agent does
description: "A lower reasoning setting answers sooner, but on some models the agent then says it will show something and never does; start at `medium`, lower it only after measuring, and check the setting reaches the model."
---

Start the model brain at `reasoning="medium"`. Lower it only after you have
measured, on your model, that the agent still does what it says it will, and
confirm the setting actually reaches the model.

**Why:** a lower setting makes the agent start speaking sooner, and on some
models it also makes the agent skip its screen actions. We replayed test
conversations in which the user asks for something the agent has to show, such
as "can I see the pricing?". On GPT-6 Sol at `low`, 17 of 36 replies said
something like "let me show you the pricing" and then never opened it. At
`medium`, none did, and the agent started speaking about a quarter of a second
later. The next model behaved differently: GPT-6.1 Terra at `low` missed the
action on 2 of 126 replies. So the same setting is safe on one model and breaks
another, and only a measurement on your model tells you which. Separately, an
early comparison was wrong without anyone noticing: it ran through LiteLLM with
`drop_params` on, which silently drops `reasoning_effort` for a model LiteLLM
does not list as a reasoning model, so "none", "low" and "medium" all ran at the
model's default.

**How to apply:** pass `reasoning` to the constructor. `OpenAIBrain` takes `"none"`, `"low"`, `"medium"` or `"high"` and sends it as the Responses API's reasoning effort. `model` has no default, so always pass one.

```python
from openai import AsyncOpenAI

from voqalize.sdk.openai import OpenAIBrain


class Concierge(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You are a booking assistant on a voice call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
```

On `LiteLLMBrain` the parameter has the same name, `reasoning`, and is sent as `reasoning_effort`. The SDK also marks it allowed, so LiteLLM's drop does not apply to it. Reach OpenAI's GPT-6 models through the Responses route, `"openai/responses/<model>"`, which is where tools and reasoning effort work together:

```python
from voqalize.sdk.litellm import LiteLLMBrain


class Concierge(LiteLLMBrain):
    def __init__(self) -> None:
        super().__init__(
            system_instruction="You are a booking assistant on a voice call.",
            model="openai/responses/gpt-6.1-terra",
            reasoning="medium",
        )
```

Edge cases:

- If you call LiteLLM yourself, outside the SDK, add `allowed_openai_params=["reasoning_effort"]` to the call, or the setting is dropped for any model LiteLLM does not list.
- On Gemini the knob is the thinking level, and it is a latency setting too: measure first audio before you change it.
- To measure, replay turns where the agent has to show something and count the replies that promise it without doing it. Do this for each model and each setting you consider; a model's score on text alone does not tell you.

Related: [Speak with every action](/rules/speak-with-the-action/) · [Cover a turn that came back silent](/rules/silent-turn/) · [Reference: brain constructors](/reference/brain/#the-constructors)
