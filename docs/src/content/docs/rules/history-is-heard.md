---
title: History is what the user heard
description: After an interruption, keep the part the user heard (Finalize.heard), never what you generated; a unit nobody heard leaves history, and the user's turns stay verbatim.
---

Record each spoken unit as `Finalize.heard`, the prefix of your text that reached the user, and never as the text you generated. A unit with nothing heard is not a turn in your history.

**Why:** The model plans its next reply from history. A history that holds a sentence the user was cut off before hearing makes the model refer to it, repeat a number the user never got, or skip something it thinks it said. Transcripts and logs agree with the wrong record, so only the recording shows the gap. A related shape has also gone wrong in production: after turns were cancelled before any reply, one call's history held four user turns in a row and no assistant turn, and the model went on to speak the caller's lines in the first person. The cause was never proven, and the model brains in the SDK can leave the same shape (below), so test for it.

**How to apply:**

- With `OpenAIBrain`, `GeminiBrain` or `LiteLLMBrain` you do nothing. On each `on_finalize` they cut the unit down to `fin.heard`, remove a unit with nothing heard, and record the greeting from the one finalize that has no unit waiting. If you override `on_finalize`, call `super().on_finalize(session, fin)` first.
- If you keep your own history, queue each unit where you open it and settle it in `on_finalize`, as below. The n-th finalize belongs to the n-th unit you opened.
- A unit with `heard == ""` leaves history. The user turn before it stays, so two user turns can sit side by side. Join them into one so roles alternate, and keep the user's words verbatim.
- Test it: cancel a turn before any reply, then check that the next model request ends with the user's words and nothing the user never heard.

```python
from collections import deque

from voqalize.sdk import Brain, Finalize, Session, SpeechChunk, SpeechEnd, SpeechStart, UserMessage


def add_user_turn(history: list[dict[str, str]], text: str) -> None:
    """A user turn, joined to the one before it when nothing answered that one."""
    if history and history[-1]["role"] == "user":
        history[-1]["text"] += " " + text
    else:
        history.append({"role": "user", "text": text})


class Desk(Brain):
    def __init__(self, model) -> None:
        self.model = model  # anything with an async `stream(history)` yielding strings
        self.history: list[dict[str, str]] = []
        self._awaiting: deque[dict[str, str]] = deque()  # one finalize is owed per unit

    async def on_user_message(self, session: Session, msg: UserMessage):
        add_user_turn(self.history, msg.text)
        unit: dict[str, str] | None = None
        async for piece in self.model.stream(self.history):
            if not piece:
                continue
            if unit is None:
                unit = {"role": "assistant", "text": ""}
                self.history.append(unit)
                self._awaiting.append(unit)
                yield SpeechStart()
            unit["text"] += piece
            yield SpeechChunk(piece)
        if unit is not None:
            yield SpeechEnd()

    async def on_finalize(self, session: Session, fin: Finalize) -> None:
        if not self._awaiting:  # the greeting: no unit of ours is waiting
            if fin.heard:
                self.history.append({"role": "assistant", "text": fin.heard})
            return
        unit = self._awaiting.popleft()
        if fin.heard:
            unit["text"] = fin.heard
        else:  # nobody heard it, so it is not a turn
            self.history = [c for c in self.history if c is not unit]
```

If you rewrite text before it is spoken (spelled-out prices, expanded ids), `heard` is the rewritten text. Map it back to the form you want the model to read before you store it.

Related: [Speak with every action](/rules/speak-with-the-action/) · [Survive a cancelled turn](/rules/cancel-safe/) · [Transcripts and heard truth](/build/brain/transcripts/) · [Context](/build/brain/context/) · [Test the brain](/build/testing/)
