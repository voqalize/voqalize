---
title: Survive a cancelled turn
description: "A turn can be cancelled before the user hears a word and then asked again (11.6% of owed turns; a third for one customer), so every side effect must be safe to repeat; key each write on the session, the action and its target."
---

Write every action so that running it twice has the effect of running it once. Voqalize can cancel your turn before the user hears a word, then hand your brain the same request again, usually with more words in it.

**Why:** A user who pauses and then goes on cancels the reply owed to the first half. Measured on production calls from 2026-11-28 to 2026-12-10, a third of the turns owed a reply were cut before the user heard any of it for one customer, and 11.6% across the others. The SDK delivers the cut as `asyncio` task cancellation: the generator behind `on_user_message` is closed at whatever it is awaiting, and its `finally` blocks run. A tool awaiting inside the turn is cancelled at that await. A write that was half sent gets sent again on the next turn, and a charge or a booking happens twice.

**How to apply:**

- Derive an idempotency key from what the action is, never from the turn: the session id, the action name and the row it targets. The turn's text changes between the first ask and the second.
- Pass the key to your backend, which must return the earlier result for a key it has seen.
- Run the write in a task of its own, held in a set. The turn's cancellation does not reach it, so the write is neither half done nor abandoned, and the tool still returns within its 20 ms budget.
- Return a result that says what happened ("placing the order"), not a promise the write has not kept yet.

```python
import asyncio
from typing import Protocol

from openai import AsyncOpenAI
from pydantic import BaseModel
from voqalize.sdk.openai import OpenAIBrain


class Backend(Protocol):
    async def place_order(self, cart_id: str, *, idempotency_key: str) -> None: ...


class PlaceOrder(BaseModel):
    cart_id: str


class Orders(OpenAIBrain):
    def __init__(self, backend: Backend) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            model="gpt-6.1-terra",
            reasoning="medium",
            system_instruction="You take orders by voice. Answer in a sentence or two.",
        )
        self.backend = backend
        self._writes: set[asyncio.Task[None]] = set()

    @property
    def tools(self):
        return [self.place_order]

    async def place_order(self, args: PlaceOrder) -> str:
        """Place the order for the cart the user just confirmed."""
        key = f"{self.session.id}:place_order:{args.cart_id}"
        task = asyncio.create_task(self.backend.place_order(args.cart_id, idempotency_key=key))
        self._writes.add(task)
        task.add_done_callback(self._writes.discard)
        return "placing the order"
```

The same cart under the same session gives the same key, so a repeated call is a no-op at the backend. Do reads freely; they repeat harmlessly. Before charging, sending or deleting, prefer a click to confirm over a spoken "yes" ([Never block on the UI or a person](/rules/never-block/)).

Related: [Actions are small and repeatable](/rules/small-actions/) · [Tools return in 20 ms](/rules/tool-budget/) · [Turn on redial before you redeploy](/rules/redial/) · [Tools](/build/brain/tools/) · [Speaking](/build/brain/speaking/)
