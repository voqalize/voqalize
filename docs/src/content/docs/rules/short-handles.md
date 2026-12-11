---
title: Short handles, never tokens
description: Keep long opaque ids and tokens out of the model's context; give it a short handle and map it back to the real value in code.
---

Never ask the model to carry a long opaque value (a signed token, a UUID, a URL) from one tool call to the next. Keep the value in the brain. If the model must name one of several, give each a short handle and look the value up in code.

**Why:** A model retypes what it was given, and a long string is a long chance to drift. In a banking demo, a sign-in produced a 324-character signed token, and the brain's note told the model to pass it back byte for byte on every later call, for up to eight tool rounds. A single changed character made the check fail, and the failure reached the caller as "the login didn't work". The prompt already said "never invent, guess or reuse from memory", which is what a team writes after watching it fail. This was found in a review of the code, not a captured call. The fix was a six-character handle minted by the brain and compared in code, with a log line that tells "the model mangled it" from "it never had one".

**How to apply:**

- Best: no handle at all. Hold the token on the brain (`self.token`) and let tools use it. The model never sees it.
- When the model must pick one of several (documents, rows, offers), mint a handle of a few characters from an alphabet without look-alike letters, and keep the map in the brain.
- Resolve the handle in the tool. An unknown handle returns a `NOT DONE` result that tells the model to read the list again.
- Handles are also easy to speak, and ids are never read aloud ([Write for the ear](/rules/write-for-the-ear/)).

```python
import secrets
from typing import Any

from openai import AsyncOpenAI
from pydantic import BaseModel

from voqalize.sdk.openai import OpenAIBrain

ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"  # no I, L, O or U


class Which(BaseModel):
    """One document, by the handle the list gave it."""

    handle: str


class Desk(OpenAIBrain):
    def __init__(self, vault: Any) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You help customers find their documents. Say a line with every tool call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.vault = vault
        self._by_handle: dict[str, str] = {}

    def mint(self, document_id: str) -> str:
        handle = "".join(secrets.choice(ALPHABET) for _ in range(4))
        self._by_handle[handle] = document_id
        return handle

    @property
    def tools(self):
        return [self.open_document]

    async def open_document(self, args: Which) -> str:
        """Open one document on screen, by its handle."""
        document_id = self._by_handle.get(args.handle.strip().upper())
        if document_id is None:
            return "NOT DONE: no such handle. NEXT: list the documents again and use a handle from it."
        self.session.dispatch(self.vault.open_action(document_id))
        return "Done: it is open on screen."
```

Related: [Identity comes from init](/rules/identity-from-init/) · [The model never hears a secret](/rules/no-secrets-to-the-model/) · [The tool result is the script](/rules/result-is-the-script/) · [Tools](/build/brain/tools/)
