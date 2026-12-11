---
title: Read the screen, don't remember it
description: Keep the screen out of the context and give the model a read tool; version the screen so an action aimed at a stale read is refused until the model reads again.
---

Don't paste the screen into the model's context. Keep your own mirror of it, give the model a `@needs_result_now` read tool, and version the mirror. When the user moves the screen, the note names what they did; an action taken on an old read is refused until the model reads again.

**Why:** On one 123-second production call, the page pushed the whole cart into the context on every change: 21 copies, about 4,700 tokens, each marked authoritative and none saying which was current. The model reasoned from whichever it noticed, and on a second call it read a snapshot aloud instead of answering. The fix: one line naming what the user just did, and a read tool that serves the brain's own mirror, which is fast and silent. A version number then makes the read enforceable rather than requested, because a model that does not re-read holds ids and figures that may name something else.

**How to apply:**

- Fold page events into a mirror in `on_rtvi`; a brain's own `dispatch` is not an event.
- The version moves only when the user moves the screen, so an ordinary turn pays no extra hop.
- The note names the act, never the values: "The customer changed a quantity", not the cart. Say to call the read tool first.
- Every tool that acts on the screen checks `stale()` and returns a retriable `NOT DONE`.

```python
from openai import AsyncOpenAI
from pydantic import BaseModel

from voqalize.sdk import AppEvent, AppEvents, RTVIMessage, Session
from voqalize.sdk.openai import OpenAIBrain, needs_result_now


class QuantitySet(AppEvent):
    item_id: str
    quantity: int


EVENTS = AppEvents(QuantitySet)


class Screen:
    """What the model may assume about a screen the brain does not own."""

    def __init__(self) -> None:
        self.cart: dict[str, int] = {}
        self.version = 0
        self._read = 0

    def moved(self) -> None:
        self.version += 1

    def read(self) -> str:
        self._read = self.version
        return "\n".join(f"{item}: {qty}" for item, qty in self.cart.items()) or "The cart is empty."

    def stale(self) -> str | None:
        if self._read == self.version:
            return None
        return "NOT DONE: the screen moved since you last read it. NEXT: call read_screen, then try again."


class Quantity(BaseModel):
    """Set one row's quantity."""

    item_id: str
    quantity: int


class Desk(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You help customers with their cart. Say a line with every tool call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.screen = Screen()

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        match EVENTS.parse(msg):
            case QuantitySet() as e:
                self.screen.cart[e.item_id] = e.quantity
                self.screen.moved()
                self.append_note("The customer changed a quantity. Call read_screen before you act on the screen.")

    @property
    def tools(self):
        return [self.read_screen, self.set_quantity]

    @needs_result_now
    async def read_screen(self) -> str:
        """What is on the customer's screen right now."""
        return self.screen.read()

    async def set_quantity(self, args: Quantity) -> str:
        """Set one row's quantity on screen."""
        if (why := self.screen.stale()) is not None:
            return why
        self.screen.cart[args.item_id] = args.quantity
        return "Done."
```

The SDK's Stage `Mirror` keeps a version per slice of page state and renders it for the model ([Stage](/build/stage/)); the refusal above is your brain's own check. A tool that returns the screen returns prose, not a dict repr.

Related: [State comes from your backend](/rules/state-from-backend/) · [Actions are small and repeatable](/rules/small-actions/) · [The tool result is the script](/rules/result-is-the-script/) · [Context and history](/build/brain/context/) · [Stage](/build/stage/)
