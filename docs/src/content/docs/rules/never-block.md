---
title: Never block on the UI or a person
description: A tool that needs a click or a decision puts it on screen and returns at once; the answer arrives later as an event, and the next turn sees it.
---

A tool never waits for the user to tap, sign in or choose. It puts the sheet, picker or form on screen, returns what it did, and the user's answer arrives at `on_rtvi` as an event. Anything that must happen first is a parameter the model cannot invent.

**Why:** The user may never do the thing, may do it much later, or may have done it already, so a tool that waits models a handshake that does not exist. While it waits, the turn stays open and nothing after the call is spoken. A bank demo's sign-in and account-picker tools awaited the caller's screen action; they were rebuilt to announce and return, and the owner's ruling since is that nothing blocks on the UI.

**How to apply:**

- Dispatch the sheet with a one-time id (a nonce) and return at once: "The sheet is up. Wait to be told what they chose."
- Handle the answer in `on_rtvi`: check the nonce, append one note, and let the model read it with the user's next message. A tap never starts the agent talking.
- The commit belongs to the tap, in your app, not to the model.
- For a dependency, make the dependent tool require a value only the answer can produce, and return a `NOT DONE` that names what must happen first.

```python
import uuid
from typing import Any, Literal

from openai import AsyncOpenAI
from pydantic import BaseModel

from voqalize.sdk import Action, AppEvent, AppEvents, RTVIMessage, Session
from voqalize.sdk.openai import OpenAIBrain


class OpenConfirm(Action):
    nonce: str
    summary: str


class ConfirmAnswered(AppEvent):
    nonce: str
    answer: Literal["yes", "no"]


EVENTS = AppEvents(ConfirmAnswered)


class Summary(BaseModel):
    """The booking to confirm, in one line the user can read."""

    summary: str


class Booked(BaseModel):
    """A booking the user has confirmed."""

    nonce: str


class Desk(OpenAIBrain):
    def __init__(self, calendar: Any) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction=(
                "You book appointments. The user confirms on screen; you never confirm for them. "
                "Say a line with every tool call."
            ),
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.calendar = calendar
        self._open: dict[str, str] = {}
        self._confirmed: dict[str, str] = {}

    @property
    def tools(self):
        return [self.confirm_on_screen, self.book]

    async def confirm_on_screen(self, args: Summary) -> str:
        """Put the booking on screen for the user to confirm. Returns at once."""
        nonce = uuid.uuid4().hex[:6]
        self._open[nonce] = args.summary
        self.session.dispatch(OpenConfirm(nonce=nonce, summary=args.summary))
        return f"The sheet is up (ref {nonce}). Wait to be told what they chose."

    async def book(self, args: Booked) -> str:
        """Book what the user confirmed, by its ref."""
        summary = self._confirmed.pop(args.nonce, None)
        if summary is None:
            return "NOT DONE: nothing is confirmed under that ref. NEXT: wait for the user to confirm on screen."
        await self.calendar.add(summary)
        return f"Done: booked {summary}."

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        match EVENTS.parse(msg):
            case ConfirmAnswered() as e:
                summary = self._open.pop(e.nonce, None)
                if summary is None:
                    return  # not a sheet this session has open
                if e.answer == "yes":
                    self._confirmed[e.nonce] = summary
                self.append_note(f"On screen, the user {'confirmed' if e.answer == 'yes' else 'declined'}: {summary} (ref {e.nonce})")
```

Test it in two steps, because the turn finishes on its own ([Tools](/build/brain/tools/#a-tool-that-needs-a-person-announces-and-returns)).

Related: [Tools return in 20 ms](/rules/tool-budget/) · [The tool result is the script](/rules/result-is-the-script/) · [The model never hears a secret](/rules/no-secrets-to-the-model/) · [Tools](/build/brain/tools/#a-tool-that-needs-a-person-announces-and-returns) · [Context and history](/build/brain/context/)
