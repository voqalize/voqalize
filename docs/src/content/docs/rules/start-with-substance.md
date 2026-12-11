---
title: Start with substance
description: Voqalize has already acknowledged the turn with a line that fits it ("Let me check.", "Let's add it."); never open with filler; if you write your own openers, turn ack off.
---

Open your reply on the answer or on what you are doing. Voqalize says a short acknowledgement matched to the turn as soon as the user stops, so an opener of your own is a second one.

**Why:** the acknowledgement is a line chosen from what the user asked: "Let me check." for a lookup, "Let's add it." for an addition, "Comparing them." for a comparison, "Pulling it up." for something to show. A prompt that told the model to start with a tiny phrase so audio begins at once made callers hear two acknowledgements back to back. One agent added its own nod when a slower model delayed the first word, then removed it when the runtime's acknowledgement covered the wait.

**How to apply:**

- Delete any instruction that asks for an opener ("start with a short phrase", "acknowledge first"). Do not add "never open with…" beside it: removing the instruction removes the behavior.
- Leave the wait to Voqalize. Do slow work before you first speak, and open on the answer.
- If you do want your own openers, turn ack off for the session. It applies from the next turn, so do it in `on_session_start`.

```text
Before:  Start every reply with a short phrase such as "Sure" so the user hears
         something right away, then answer.
After:   (the line is gone; the prompt says only what to answer and what to show)
```

```python
from voqalize.sdk import Brain
from voqalize.sdk.wire import AckConfig, Config


class MyBrain(Brain):
    async def on_session_start(self, session):
        await session.configure(Config(ack=AckConfig(enabled=False)))
```

Acknowledgements are said only in the languages Voqalize has a vocabulary for. In others the user hears none, and your reply is the first thing they hear.

A line that carries content is not filler. "Adding it now." said with a tool call is the reply ([Speak with every action](/rules/speak-with-the-action/)).

Related: [Speak with every action](/rules/speak-with-the-action/) · [Answer first, then stop](/rules/answer-first/) · [Speaking](/build/brain/speaking/#voqalize-covers-the-wait-before-your-first-word)
