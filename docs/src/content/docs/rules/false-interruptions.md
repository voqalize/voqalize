---
title: Expect false interruptions
description: Background speech and noise can cut the agent off mid-reply, and it then waits for the user; keep replies short and turn on the idle callback so your brain can pick the thread back up.
---

Assume some cuts are false: someone else talking in the room, a cough, a TV. After a cut the agent stays silent until the user speaks, so keep replies short and set `idle.timeout_ms` so `on_user_idle` re-engages.

**Why:** Voqalize hands the floor to the user when speech over the agent is sustained, and it cannot always tell the user from a second voice. In a replay of labelled calls with side talk, bursts of background speech cut the agent 8 to 9 times out of 12, whatever the turn-end model. When a cut lands, the audio queued behind it is dropped, and the agent stays silent until the user speaks or the idle timer fires. A long answer loses the most to a false cut, and a user who said nothing sits in silence. Idle detection is off unless you set it.

**How to apply:**

- Lead with the answer and keep each reply to a sentence or two. The screen carries the detail ([Answer first, then stop](/rules/answer-first/)).
- Set `idle.timeout_ms` in `on_session_start`. Without it `on_user_idle` never fires.
- In `on_user_idle`, speak a short line that picks the thread up, such as the question you last asked. Do not nag: escalate on `idle.level`, and say nothing when you are not owed an answer.
- Keep the line out of the model's history unless the model needs to know it was said. `say_line` leaves it out by default.

```python
from openai import AsyncOpenAI
from voqalize.sdk import Session, UserIdle
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.wire import Config, IdleConfig


class Desk(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            model="gpt-6.1-terra",
            reasoning="medium",
            system_instruction="You help with orders. Answer in a sentence or two.",
        )

    async def on_session_start(self, session: Session) -> None:
        await session.configure(Config(idle=IdleConfig(timeout_ms=8000)))

    async def on_user_idle(self, session: Session, idle: UserIdle):
        if idle.level == 1:
            async for event in self.say_line("Sorry, I may have lost you. Where were we?"):
                yield event
```

`idle.timeout_ms=0` turns idle off again.

Related: [Answer first, then stop](/rules/answer-first/) · [Patience is a trade-off](/rules/patience/) · [Speaking](/build/brain/speaking/) · [Voice and language](/build/voice-and-language/#tune-turn-taking)
