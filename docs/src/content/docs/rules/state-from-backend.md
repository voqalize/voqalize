---
title: State comes from your backend
description: Each session rebuilds its state from your systems when it starts; the page never seeds the brain with a screen it loaded earlier.
---

When a call opens, the brain loads its state from your backend, using the id in `session.init`. If the backend says the cart is empty, the brain's cart is empty. After that, the page tells the brain what the user does, one named act at a time. It never hands the brain a loaded view to start from.

**Why:** A page's view is only as fresh as its last load. A brain seeded from it starts with a picture that may already be wrong, and a snapshot names no change, so the brain must compare pictures and guess which act made the difference. Our rule since September 2026: a session starts from first principles, from backend state, empty if that is what the backend says. A brain that rebuilds from the backend also survives a redial: `on_session_start` runs again on each new socket of the same call, with the same `init`, and loads the same state.

**How to apply:**

- Send an id in `init`, not state ([Identity comes from init](/rules/identity-from-init/)).
- In `on_session_start`, load the state from the system of record.
- Fold in page events in `on_rtvi` as named acts: `quantity_set` with an item id and a number, not the cart.
- Never trust a page event to carry a total. Compute it from state you hold.

```python
from typing import Any

from openai import AsyncOpenAI

from voqalize.sdk import AppEvent, AppEvents, RTVIMessage, Session
from voqalize.sdk.openai import OpenAIBrain


class QuantitySet(AppEvent):
    item_id: str
    quantity: int


class RowRemoved(AppEvent):
    item_id: str


EVENTS = AppEvents(QuantitySet, RowRemoved)


class Desk(OpenAIBrain):
    def __init__(self, backend: Any) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You help customers with their cart. Say a line with every tool call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.backend = backend
        self.cart: dict[str, int] = {}

    async def on_session_start(self, session: Session) -> None:
        # Whatever the backend holds, including nothing. The page seeds nothing.
        self.cart = await self.backend.cart(session.init["customer_id"])

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        match EVENTS.parse(msg):
            case QuantitySet() as e:
                self.cart[e.item_id] = e.quantity
            case RowRemoved() as e:
                self.cart.pop(e.item_id, None)
```

Related: [Identity comes from init](/rules/identity-from-init/) · [Read the screen, don't remember it](/rules/read-the-screen/) · [Actions are small and repeatable](/rules/small-actions/) · [Context and history](/build/brain/context/) · [Redial](/rules/redial/)
