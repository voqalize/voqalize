---
title: Answer first, then stop
description: Lead with the answer, keep it short, ask one question at a time; the screen carries the detail.
---

Make the first words of the reply the answer. Keep the reply to a few short sentences, end with at most one question, and put the detail on the screen.

**Why:** a user can cut in at any moment, and a long answer gives them more to shout over. Speech is slow, and the user cannot skim it. One agent's first prompt asked for "one short line and a call", and she never said anything about the screen. The version that worked had three parts: the answer, a call that shows it, and a hand-back with one question. Worked dialogues in the prompt raised that agent's eval pass rates more than extra rules did.

**How to apply:**

- Put these rules in the prompt, in plain words and with a worked example: the first word is the answer; one idea and one number per sentence; about three or four short sentences; one question at the end, and never a generic "anything else?".
- Name what to leave to the screen: lists, ids and long options are shown, not read. Offer two or three options at most.
- Do not make it a one-word reply. "Yes." alone is abrupt; give the answer and the one thing the user needs next.

```python
from openai import AsyncOpenAI

from voqalize.sdk.openai import OpenAIBrain

PROMPT = """You are a booking assistant on a voice call.
Your first word is the answer. A reply is three or four short sentences, one
idea each. Show detail on screen instead of reading it. End with one specific
question, never "anything else?".
Example:
  User: Is the May 4th slot free?
  You: Yes, the May 4th slot is free. I've put it on your screen. Shall I hold it?"""


class Concierge(OpenAIBrain):
    def __init__(self) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction=PROMPT,
            model="gpt-6.1-terra",
            reasoning="medium",
        )
```

Related: [Start with substance](/rules/start-with-substance/) · [Write for the ear](/rules/write-for-the-ear/) · [Expect false interruptions](/rules/false-interruptions/) · [Design](/design/#prompt-design-for-voice)
