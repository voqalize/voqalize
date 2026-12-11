---
title: Reasoning changes what the agent does
description: "At `low`, one OpenAI model skipped a promised screen action on 17 of 36 turns, and at `medium` on none; set reasoning on purpose, and know that plain LiteLLM drops `reasoning_effort` for models it doesn't list."
---

Set `reasoning="medium"` on the model brain, and confirm the setting reached the model. A lower setting is faster but the agent can say it will show something and not do it.

**Why:** we compared reasoning levels on 36 real-call turns that needed a screen action. At `low`, the model skipped the action it had promised on 17 of them; at `medium`, on none. At `low` it barely reasons, and on about half of those turns it talked about a section without opening it. The cost is time: first audio came a fraction of a second later at `medium` (about 1.4 s against about 1.2 s at the median). Separately, an early comparison was wrong for the same reason in reverse: the runs went through LiteLLM with `drop_params` on, which drops `reasoning_effort` without a word for a model it does not list as a reasoning model. "None", "low" and "medium" were all the model's default. The numbers above come from one model; a newer one can behave differently, so re-measure on yours.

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
- To choose a model, replay real-call turns that need a screen action and count the skipped ones. Do not trust a model's score on text alone.

Related: [Speak with every action](/rules/speak-with-the-action/) · [Cover a turn that came back silent](/rules/silent-turn/) · [Reference: brain constructors](/reference/brain/#the-constructors)
