---
title: Actions are small and repeatable
description: One action names one row and one change and is safe to apply twice, so a late or repeated delivery cannot undo what the user did by hand.
---

Make each action carry one change to one thing: the row it names, and what happened to it. Make it safe to apply twice by setting a value, not adding to it. Do not send the whole screen, a whole row or a state blob after every edit, in either direction.

**Why:** A whole-state push makes every update a rewrite that can undo what the user did by hand a moment earlier. One demo's cart grew three guards (`pinned`, `keepChoice`, `offersPin`) to defend the screen from its own brain; they were not the fix. Fine granularity was: a `RowQuestion` that carries only a question cannot un-match a row, however stale it is. Granularity also settles ordering. Three background jobs that finish together dispatch in the order they completed; when each action names its own row, that order stops mattering. Corrections follow the same rule: "make it three" is `set_quantity` on the row, never remove-and-add, because the user loses their place on screen.

**How to apply:**

- Name one action per kind of change: `RowMatched`, `RowQuantity`, `RowQuestion`. Each carries the row's id and only the field it changes.
- Say the value, not the delta: `quantity=3`, not "one more". Applied twice, it is still 3. If the user asked for "one more", compute the new value in the brain and send that.
- Send the same shape from the page: "quantity of this row is now 3", never the cart.
- Treat an unknown row as a no-op, so a late action is harmless.

```python
from openai import AsyncOpenAI
from pydantic import BaseModel

from voqalize.sdk import Action
from voqalize.sdk.openai import OpenAIBrain


class RowQuantity(Action):
    row_id: str
    quantity: int


class RowQuestion(Action):
    row_id: str
    question: str


class SetQuantity(BaseModel):
    """Set one row's quantity to a number."""

    row_id: str
    quantity: int


class Desk(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You take orders. Say a line with every tool call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.rows: dict[str, int] = {}

    @property
    def tools(self):
        return [self.set_quantity]

    async def set_quantity(self, args: SetQuantity) -> str:
        """Make one row's quantity this number. Safe to call twice."""
        if args.row_id not in self.rows:
            return "NOT DONE: no such row. NEXT: ask which one they mean."
        self.rows[args.row_id] = args.quantity
        self.session.dispatch(RowQuantity(row_id=args.row_id, quantity=args.quantity))
        return f"Done: quantity is {args.quantity}."
```

A turn can be cancelled and asked again, so a repeated action must change nothing it should not ([Survive a cancelled turn](/rules/cancel-safe/)). Every declared field of an action is sent, `None` included, so the page handles one shape; that is the class's shape, not permission to resend the row ([Actions](/build/brain/actions/)).

Related: [Read the screen, don't remember it](/rules/read-the-screen/) · [State comes from your backend](/rules/state-from-backend/) · [Survive a cancelled turn](/rules/cancel-safe/) · [Actions](/build/brain/actions/) · [Context and history](/build/brain/context/)
