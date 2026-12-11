---
title: The greeting is a fixed line
description: A string or a template over `session.init`, never a model call.
---

Return the greeting from `greet` as a written string, or a template over `session.init`. Never call a model there.

**Why:** the greeting is the one moment a user sits on a connected session and hears nothing. A model call in `greet` puts a full round trip at that moment, which makes it the most expensive latency in the product. The first sample brains generated their opening; we deleted that path and made `greet` return a string, so the SDK cannot be asked to generate it.

**How to apply:** write the line. If it needs the user's name or the page they came from, take it from `session.init`, which your server set and `on_session_start` has already read (it runs before `greet`). Look the name up if you must; do not generate the sentence.

```python
from voqalize.sdk import Brain

GREETINGS = {
    "pricing": "I can walk you through the plans. What are you comparing?",
    "support": "This is support. What's going wrong?",
}


class Concierge(Brain):
    async def on_session_start(self, session):
        self.name = session.init.get("first_name")
        self.landing = session.init.get("landing", "support")

    async def greet(self, session):
        line = GREETINGS.get(self.landing, GREETINGS["support"])
        return f"Hi {self.name}. {line}" if self.name else f"Hi. {line}"
```

Edge cases:

- Return `None` to open silently, which suits an agent that waits to be addressed.
- When the exact words matter (a disclosure that the user is talking to an AI), a fixed line is also the only way to be sure of them.
- The greeting is spoken in the voice's language, so a multilingual agent keeps one line per language.
- Send identifiers in `init`, not personal data.

Related: [Identity comes from init](/rules/identity-from-init/) · [Start with substance](/rules/start-with-substance/) · [Build the brain](/build/brain/)
