---
title: End only after goodbye
description: "End the call only once the user has said goodbye; say yours in the same reply, and call session.end() after it is yielded so it plays in full."
---

Give the model an `end_call` tool, but have your code refuse it unless the user's words contain a goodbye. When it passes, the model says its goodbye in the same reply, and your brain calls `session.end()` after that reply has been yielded.

**Why:** On 2026-11-16 a production call ended itself during a test, before the user had said goodbye. The agent now refuses to end unless the user's words contain one. Ordering matters as much: the generator body resumes only after the SDK has consumed everything it yielded, and Voqalize ends on a control frame that is delivered in order, so a goodbye yielded first and `session.end()` second is heard in full. End first, and the user hears half of it, or none.

**How to apply:**

- Write the guard in code, over the user's text for this turn. Never end on "thanks", "okay", "cool" or silence.
- Return a refusal that tells the model to carry on, so it does not go quiet.
- Tell the model in the tool's docstring to say a short goodbye in the same reply.
- Set a flag in the tool, and call `session.end(reason=...)` after the reply has been yielded. Calling it from inside the tool would hang up before the goodbye is spoken.
- `session.end()` is idempotent. Call it with no goodbye to abandon a call.

```python
import re

from openai import AsyncOpenAI
from voqalize.sdk import Session, UserMessage
from voqalize.sdk.openai import OpenAIBrain

GOODBYE = re.compile(r"\b(good ?bye|bye|that'?s all|i'?m done|talk to you later)\b", re.IGNORECASE)


class Desk(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            model="gpt-6.1-terra",
            reasoning="medium",
            system_instruction="You help with orders. Answer in a sentence or two.",
        )
        self._heard = ""
        self._ending = False

    @property
    def tools(self):
        return [self.end_call]

    async def end_call(self) -> str:
        """End the call, only when the user has said goodbye or that they are done.
        Say a short goodbye in the same reply."""
        if not GOODBYE.search(self._heard):
            return "Not ended: they did not say goodbye. Carry on the conversation."
        self._ending = True
        return "ok: the call closes after your goodbye."

    async def on_user_message(self, session: Session, msg: UserMessage):
        self._heard = msg.text
        async for event in super().on_user_message(session, msg):
            yield event
        if self._ending:
            session.end(reason="goodbye")
```

Related: [Speak with every action](/rules/speak-with-the-action/) · [Never block on the UI or a person](/rules/never-block/) · [Speaking](/build/brain/speaking/) · [Brain reference](/reference/brain/)
