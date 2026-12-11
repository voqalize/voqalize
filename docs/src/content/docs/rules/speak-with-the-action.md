---
title: Speak with every action
description: A reply that only calls a tool is silence on the line; say a line and act in the same reply.
---

Tell the model to say a short line and call the tool in the same reply. A reply made only of tool calls leaves the user hearing nothing while the screen moves.

**Why:** the turn ends when the model's response ends. A response made of calls alone has no speech, so the user hears silence until they speak again, or until Voqalize's line for a slow turn fires after 15 s ("Sorry, that's taking longer than I expected."). On dialed calls in September 2026 the model called action tools in silence on most of our sample agents, and the prompt alone did not hold at low reasoning, which is why a written line sits under it ([Cover a turn that came back silent](/rules/silent-turn/)).

**How to apply:**

- Put the rule near the top of the prompt, with an example.
- Make the line say what the call does or shows ("Adding it now."), not a promise of more to come ("Let me check…"). After the call there is no second word unless the tool is marked `@needs_result_now`.
- Run the model at `reasoning="medium"`: see [Reasoning changes what the agent does](/rules/model-reasoning/).

```python
from openai import AsyncOpenAI

from voqalize.sdk import Action
from voqalize.sdk.openai import OpenAIBrain

PROMPT = """You are a booking assistant on a voice call.
Every reply starts with words. When you use a tool, say what you are doing or
showing in the same reply as the call. A reply that is only a tool call is
silence, and the user hears nothing.
Example: "Here are the dates for May." and call show_dates in the same reply."""


class ShowDates(Action):
    month: str


class Concierge(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction=PROMPT,
            model="gpt-6.1-terra",
            reasoning="medium",
        )

    @property
    def tools(self):
        return [self.show_dates]

    async def show_dates(self, month: str) -> str:
        """Put a month's open dates on screen."""
        self.session.dispatch(ShowDates(month=month))
        return "Shown."
```

A silent turn can be right, when the screen is the whole answer. Voqalize fills nothing for you; if a turn may end without speech on purpose, change or turn off the slow-turn line ([Speaking](/build/brain/speaking/#the-line-for-a-slow-turn)).

Related: [Cover a turn that came back silent](/rules/silent-turn/) · [Start with substance](/rules/start-with-substance/) · [Tools](/build/brain/tools/#speak-first-and-call-in-the-same-response)
