---
title: The model never hears a secret
description: Users type sign-ins, never say them; withhold spoken digits before the model sees them, and sign a user in only on your page's own sign-in event.
---

The user types a phone number, PIN or one-time code into your page. The agent never asks for one, reads one back or holds one. If the user says digits aloud anyway, take them out of the turn before the model sees it. Only your page's own sign-in event, sent when the user presses the button, signs a user in.

**Why:** Two bank-demo incidents. First, signed out, a user said "check my transactions" and the model called a screen tool that set `signed_in = True`, so the dashboard and 101 transactions appeared with no sign-in at all: the brain held the power to sign in. Second, a dental demo had `send_code` and `verify_code` tools, so mobile numbers and codes sat in the model's context. Both were fixed the same way. The page sends a sign-in event carrying the user's id and first name, never the number. The tools were removed. In the dental demo, the end-to-end test asserts that no model request holds the number or the code.

**How to apply:**

- Add a tool that puts the sign-in on screen and returns at once. Its result tells the model to ask the user to type it.
- In `on_user_message`, replace spoken digit runs with a mark before calling `super()`. The model then reads only that something was said. Leave money amounts alone.
- Declare the sign-in as a page event with a `by` field, and ignore it unless `by` is `"visitor"`. The agent's own actions never sign anyone in.
- Say in the prompt: "If they say a number or a code aloud anyway, you will see only that they said it."

```python
import re
from collections.abc import AsyncGenerator
from typing import Any, Literal

from openai import AsyncOpenAI

from voqalize.sdk import Action, AppEvent, AppEvents, RTVIMessage, Session, UserMessage
from voqalize.sdk.openai import OpenAIBrain

DIGITS = r"(?:\d|zero|one|two|three|four|five|six|seven|eight|nine)"
RUN = re.compile(rf"\b{DIGITS}(?:[\s,.-]*{DIGITS}){{3,}}\b", re.IGNORECASE)
MONEY = re.compile(r"[$₹]|\b(?:dollars?|rupees?|hundred|thousand|lakh)\b", re.IGNORECASE)


def withhold(text: str) -> tuple[str, bool]:
    """The text with spoken digit runs replaced, and whether any were."""
    if MONEY.search(text):
        return text, False
    out, n = RUN.subn("[digits, not kept]", text)
    return out, n > 0


class ShowSignIn(Action):
    pass


class SignedIn(AppEvent):
    customer_id: str
    first_name: str = ""
    by: Literal["visitor", "agent"] = "visitor"


EVENTS = AppEvents(SignedIn)


class Desk(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction=(
                "You help customers with their accounts. They type their sign-in; "
                "you never ask for a number or code. If they say one aloud anyway, "
                "you will see only that they said it. Ask them to type it."
            ),
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.customer_id: str | None = None

    @property
    def tools(self):
        return [self.ask_to_sign_in]

    async def ask_to_sign_in(self) -> str:
        """Put the sign-in on screen. They type it themselves."""
        self.session.dispatch(ShowSignIn())
        return "The sign-in is on screen. NEXT: ask them to type it; never ask them to say it."

    def on_user_message(self, session: Session, msg: UserMessage) -> AsyncGenerator[Any, None]:
        text, withheld = withhold(msg.text) if self.customer_id is None else (msg.text, False)
        if withheld:
            self.append_note("They said digits aloud. Not kept. Ask them to type them.")
        return super().on_user_message(session, UserMessage(text=text, language=msg.language))

    async def on_rtvi(self, session: Session, msg: RTVIMessage) -> None:
        match EVENTS.parse(msg):
            case SignedIn(by="visitor") as e:
                self.customer_id = e.customer_id
                self.append_note(f"{e.first_name or 'The customer'} signed in on screen.")
            case SignedIn():
                pass  # not the user's own hand: ignored
```

A spoken digit run is withheld only while the user is signed out, so a number they give for a callback later is still heard. The demos' own filter also covers Hindi digit words and codes spoken as "OTP"; extend yours for the languages you serve. Test it by asserting on what the model was sent ([Test in text, then dial](/rules/test-in-text/)).

Related: [Identity comes from init](/rules/identity-from-init/) · [Short handles, never tokens](/rules/short-handles/) · [Context and history](/build/brain/context/) · [Test the brain](/build/testing/)
