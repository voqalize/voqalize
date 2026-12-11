---
title: Cover a turn that came back silent
description: "Cover it in code: a written line from what the action did (instant), or ask the model again with tools off (more natural, costs 1.3–3.4 s); neither is the default, and either way the line is in the voice's language and out of history."
---

When the model acted and said nothing, check at the end of the turn and cover it yourself. Choose either: speak a line you wrote, or ask the model once more with tools off. Either way the line is in the voice's language and stays out of the model's history.

**Why:** the prompt alone does not hold ([Speak with every action](/rules/speak-with-the-action/)). The choice trades speed for naturalness, and we measured the price. A written line is spoken the moment the turn ends. Asking again is one more model request, and the user sat through 1.3–3.4 s of silence before the first word. In our own review of a shop assistant, a written line alone "sounded like a dumb agent": the screen moved and the line said only that it had. The model's own second try talked about what it had put up. Keeping the line out of history matters too: a model shown its own turn "saying" a canned line learns to leave the saying to the brain.

**How to apply:** record what each tool did as it lands, then act in `respond` once the model's turn is over and nothing was spoken.

Way one: a written line built from the calls that landed, spoken with `say_line(remember=False)`. Keep one line per language the voice speaks, and put the figure the screen shows in it.

```python
from openai import AsyncOpenAI

from voqalize.sdk import Action, SpeechStart
from voqalize.sdk.openai import OpenAIBrain

DONE = {
    "en": "Done. {month} is on your screen.",
    "hi": "हो गया। {month} स्क्रीन पर है।",
}


class ShowDates(Action):
    month: str


class Concierge(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You are a booking assistant on a voice call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.language = "en"      # the voice's language: set it where you configure it
        self.landed: list[str] = []

    @property
    def tools(self):
        return [self.show_dates]

    async def show_dates(self, month: str) -> str:
        """Put a month's open dates on screen."""
        self.session.dispatch(ShowDates(month=month))
        self.landed.append(DONE[self.language].format(month=month))
        return "Shown."

    async def respond(self, session):
        self.landed.clear()
        spoke = False
        async for event in super().respond(session):
            spoke = spoke or isinstance(event, SpeechStart)
            yield event
        if not spoke and self.landed:
            async for event in self.say_line(self.landed[-1], remember=False):
                yield event
```

Way two: ask the model again with tools off. It sounds more natural and costs a model round trip. Replace the last block of `respond` with:

```python
from voqalize.sdk import SpeechStart
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.voice import ToolChoice


class Concierge(OpenAIBrain):
    # __init__ and tools as above: each tool appends to self.landed.
    async def respond(self, session):
        self.landed.clear()
        spoke = False
        async for event in super().respond(session):
            spoke = spoke or isinstance(event, SpeechStart)
            yield event
        if not spoke and self.landed:
            async for event in self.respond_with(session, tools=ToolChoice.NONE):
                yield event
```

Edge cases:

- If you ask again, keep the written line as the floor under it: a second silence is still silence.
- A read, a refused call and a language switch are not answers. Record nothing for them.
- Turns can overlap when the user speaks again before the last reply finishes. This sketch keeps the record on the brain; a per-turn `ContextVar` keeps two turns from sharing it.
- A turn that ends silent on purpose needs no cover. See the slow-turn line in [Speaking](/build/brain/speaking/#the-line-for-a-slow-turn).

Related: [Speak with every action](/rules/speak-with-the-action/) · [The tool result is the script](/rules/result-is-the-script/) · [Tools](/build/brain/tools/#speak-first-and-call-in-the-same-response) · [Speaking](/build/brain/speaking/)
