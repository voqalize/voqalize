---
title: The tool result is the script
description: "Return \"Done\", \"NOT DONE\", \"Already done\" or \"NEXT: …\" from every tool; the model may say only what a result says happened."
---

Write each tool's return value as the facts the model may repeat. Begin it with what happened ("Done:", "NOT DONE:", "Already done:") and, when there is a next step, end it with `NEXT:` and the options. Tell the model in the prompt never to claim an action unless a result says it happened.

**Why:** The model reads a result and speaks from it, so a vague result gets a confident, wrong sentence. A tool failure can reach the model as a bare error, and the model may still tell the user it worked. In a travel demo, each "choose this flight" step ended on a bare confirmation. The screen moved, nothing was said about what came next, and the call stalled until the user said "go ahead". Making each step return its options with a `NEXT:` fixed it. In a marketing brain, a model that promised a link and put none on screen apologized and repeated itself until a note told it plainly that the link did not land and to say nothing more.

**How to apply:**

- Spell out every outcome: done, not done with the reason, already done.
- Say what the model should do next: ask the user to type their sign-in, offer these options, say nothing more.
- Put the matching rule in the prompt: "Never say something happened unless a tool result says it did. If a result says NOT DONE, say so and use the NEXT line."

```python
from typing import Any

from openai import AsyncOpenAI
from pydantic import BaseModel

from voqalize.sdk.openai import OpenAIBrain


class Payment(BaseModel):
    """One payment to send."""

    payment_id: str


class Desk(OpenAIBrain):
    def __init__(self, bank: Any) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction=(
                "You help customers pay bills. Say a line with every tool call. "
                "Never say something happened unless a tool result says it did. "
                "If a result says NOT DONE, say so, then follow its NEXT line."
            ),
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.bank = bank
        self.signed_in = False
        self._sent: set[str] = set()

    @property
    def tools(self):
        return [self.send_payment]

    async def send_payment(self, args: Payment) -> str:
        """Send one scheduled payment."""
        if not self.signed_in:
            return "NOT DONE: they are not signed in. NEXT: ask them to sign in on screen."
        if args.payment_id in self._sent:
            return "Already done: that payment was sent earlier. Do not send it again."
        self._sent.add(args.payment_id)
        self.bank.queue(args.payment_id)
        return "Done: the payment is queued. NEXT: ask if they want to pay another bill."
```

A result is prose, not a dict repr, because a model can read a repr aloud ([Tools](/build/brain/tools/#write-results-for-the-model-not-the-ear)). If the page can refuse a move, report the refusal to the model the same way, as a note that says it did not land.

Related: [A read the user waits on owes an answer](/rules/needs-result-now/) · [Speak with every action](/rules/speak-with-the-action/) · [Tools](/build/brain/tools/) · [Context and history](/build/brain/context/)
