---
title: Turn on redial before you redeploy
description: A redeploy of your brain ends every live call unless redial is on; turn it on in on_session_start and rebuild each session's state from a store keyed by session.id.
---

Turn redial on from `on_session_start`, and keep what a call needs in a store that every instance of your brain can read, keyed by `session.id`. Without redial, a deploy of your brain ends every call it is serving.

**Why:** Once your route accepts a socket, any close ends the session, because a second connection would reach a fresh brain with none of the history. A deploy closes every socket, so every live call goes at once, and users hear the agent vanish. Two test calls on 2026-12-08 ended early with `brain_disconnected`: one when a code change restarted a brain under auto-reload, which closed its sockets with 1012, and one when a container redeployed.

**How to apply:**

- Turn it on in `on_session_start`. Check `session.can_redial` first: on a Voqalize without redial, `configure` raises `Unsupported`.
- Key state by `session.id`, in a store shared by every instance behind your URL. A brain that finds nothing stored has a new call. One that finds something has a rejoin.
- The redial runs `on_session_start` on a fresh brain, then `greet`. The greeting is not spoken again. The model's history is gone, so give it a note of where the call stood.
- Turns the brain had not answered, and turns taken while it was down, are sent again in order. Make actions safe to repeat ([Survive a cancelled turn](/rules/cancel-safe/)).
- `on_session_end` runs at least once, so key what it writes on `session.id` too.
- Drain with close code 1012 or 1001, never 1000: uvicorn closes sockets 1012 on `SIGTERM` by itself, and 1000 is a hang-up.

```python
from typing import Any, Protocol

from openai import AsyncOpenAI
from voqalize.sdk import Session
from voqalize.sdk.openai import OpenAIBrain
from voqalize.sdk.wire import Config, RedialConfig


class SessionStore(Protocol):
    """Anything every instance can read: Redis, a database, a document store."""

    async def load(self, session_id: str) -> dict[str, Any] | None: ...

    async def save(self, session_id: str, state: dict[str, Any]) -> None: ...


class Desk(OpenAIBrain):
    def __init__(self, store: SessionStore) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            model="gpt-6.1-terra",
            reasoning="medium",
            system_instruction="You help with orders. Answer in a sentence or two.",
        )
        self.store = store
        self.state: dict[str, Any] = {}

    async def on_session_start(self, session: Session) -> None:
        if session.can_redial:
            await session.configure(Config(redial=RedialConfig(enabled=True)))
        stored = await self.store.load(session.id)
        if stored is None:  # a new call
            self.state = {"cart": []}
            await self.store.save(session.id, self.state)
        else:  # a rejoin: the model's history is gone, so tell it where we were
            self.state = stored
            self.append_note(f"The call was reconnected. The cart holds: {self.state['cart']}.")
```

Redial lasts the call, and it gives up after one drop of 30 seconds or a call's total of 60 seconds, or when a socket dies within 10 seconds of opening three times in a row. Expire stored sessions, since a brain that is not connected is not told the call ended.

Related: [Survive a cancelled turn](/rules/cancel-safe/) · [Size your brain's host](/rules/size-the-host/) · [Surviving a redeploy](/build/hosting/#surviving-a-redeploy) · [Troubleshooting](/operate/troubleshooting/)
