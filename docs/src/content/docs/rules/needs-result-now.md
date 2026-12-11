---
title: A read the user waits on owes an answer
description: Mark a tool whose result the reply depends on `@needs_result_now`, and give the turn a fallback line in case the model still says nothing.
---

A tool that reads data the user is waiting to hear (a balance, a cart, what is on screen) takes `@needs_result_now`, so the model speaks the result in the same turn. Then put a written fallback line under it, because a read can still end in silence.

**Why:** In a bank demo, a user said "show me my accounts". The agent said "I'll open your accounts", called a tool that opened the screen, and the call went silent. The tool was fire-and-forget: its result waits in the context for the user's next message, so the turn ended on the promise and the balances were never said. The fix made the read `@needs_result_now`, so it returns the balances for the model to say now, and added a floor: if the model says nothing after the tool ran, the brain speaks the balances itself. A mark that is not needed has its own cost: a pause before every reply that calls it, the length of a whole model round trip.

**How to apply:**

- Mark only reads the answer depends on. Actions, screen changes, sign-in prompts and language switches stay unmarked.
- Have the tool remember a line that says what it found.
- Override `respond`. If the turn spoke nothing, say that line with `say_line(..., remember=False)`. It is instant and stays out of the model's history.

```python
from collections.abc import AsyncGenerator
from typing import Any

from openai import AsyncOpenAI

from voqalize.sdk import Session, SpeechStart
from voqalize.sdk.openai import OpenAIBrain, needs_result_now


class Desk(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You help customers with their accounts. Say a line with every tool call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.accounts: dict[str, str] = {}  # loaded in on_session_start
        self._owed: str | None = None

    @property
    def tools(self):
        return [self.my_accounts]

    @needs_result_now
    async def my_accounts(self) -> str:
        """The customer's accounts and their balances."""
        listing = ", ".join(f"{name} {amount}" for name, amount in self.accounts.items())
        self._owed = f"Here are your accounts: {listing}."
        return listing or "They have no accounts."

    async def respond(self, session: Session) -> AsyncGenerator[Any, None]:
        self._owed = None
        spoke = False
        async for event in super().respond(session):
            spoke = spoke or isinstance(event, SpeechStart)
            yield event
        if not spoke and self._owed:
            async for event in self.say_line(self._owed, remember=False):
                yield event
```

The other way to fill the silence is to ask the model once more with tools off, `respond_with(session, tools=ToolChoice.NONE)`. It sounds more natural and costs a model round trip, 1.3–3.4 s measured. Pick either; there is no default ([Cover a turn that came back silent](/rules/silent-turn/)). The line is in the voice's language and never goes into history.

Related: [Cover a turn that came back silent](/rules/silent-turn/) · [Speak with every action](/rules/speak-with-the-action/) · [The tool result is the script](/rules/result-is-the-script/) · [Tools](/build/brain/tools/#mark-the-reads-the-model-needs-now)
