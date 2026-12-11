---
title: Tools return in 20 ms
description: Prefetch in `on_session_start` and run slow work in its own task; a tool that takes longer than 20 ms makes the user wait, and the SDK logs it.
---

A tool reads memory, dispatches to the screen, starts background work and returns, all within `TOOL_BUDGET_MS`, which is 20. Load what a call will need in `on_session_start`, before the first word. Put anything slower in a task of its own and return what you started.

**Why:** Until a tool returns, nothing after the call in that response is spoken, and a marked tool's second model request cannot start. The user hears silence for as long as the tool runs. The SDK times every tool and, over the budget, logs one warning and cancels nothing: `tool Coach.weekly_average took 412ms, over the 20ms budget; the user waited for it`. A synchronous tool is refused outright, because it would block every session in the process. In production, a full garbage collection took 50–170 ms and tripped the budget; freezing the startup heap fixed it.

**How to apply:**

- Prefetch the user's data in `on_session_start` (it runs before `greet`), so a read tool is a dictionary lookup. [Identity comes from init](/rules/identity-from-init/) shows the database read.
- For work that takes longer (a search, a payment, a report), start it with `asyncio.create_task`, keep a reference so it is not collected, and return a note the model can speak about.
- When the task finishes, `session.dispatch(...)` the result to the screen and `append_note(...)` one sentence so the model knows. Both are safe from a task that outlived its turn.

```python
import asyncio
from typing import Any

from openai import AsyncOpenAI
from pydantic import BaseModel

from voqalize.sdk import Action, Session
from voqalize.sdk.openai import OpenAIBrain, needs_result_now


class ShowReport(Action):
    report_id: str


class Period(BaseModel):
    """The period the report covers, such as "March"."""

    label: str


class Desk(OpenAIBrain):
    def __init__(self, store: Any) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You are a billing assistant. Say a line with every tool call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.store = store
        self.balances: dict[str, str] = {}
        self._jobs: set[asyncio.Task[None]] = set()

    async def on_session_start(self, session: Session) -> None:
        self.balances = await self.store.balances(session.init["customer_id"])

    @property
    def tools(self):
        return [self.balance, self.start_report]

    @needs_result_now
    async def balance(self) -> str:
        """The customer's account balances."""
        return "; ".join(f"{name}: {amount}" for name, amount in self.balances.items())

    async def start_report(self, args: Period) -> str:
        """Start the statement report. It takes a while and shows on screen when ready."""
        job = asyncio.create_task(self._build(args.label))
        self._jobs.add(job)
        job.add_done_callback(self._jobs.discard)
        return "Started. It will appear on screen by itself; say so in one line."

    async def _build(self, label: str) -> None:
        try:
            report_id = await self.store.build_report(label)
        except Exception:
            self.append_note(f"The {label} report failed. Tell the user, and offer to retry.")
            return
        self.session.dispatch(ShowReport(report_id=report_id))
        self.append_note(f"The {label} report is on screen now.")
```

Background work is not cancelled when the user interrupts, so make it safe to run to the end ([Survive a cancelled turn](/rules/cancel-safe/)). A tool the user is waiting on that returns a person's answer must not wait for the person ([Never block on the UI or a person](/rules/never-block/)).

Related: [Never block on the UI or a person](/rules/never-block/) · [A read the user waits on owes an answer](/rules/needs-result-now/) · [Tools](/build/brain/tools/#a-tool-returns-within-20-ms) · [Actions](/build/brain/actions/)
