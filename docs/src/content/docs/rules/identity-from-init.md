---
title: Identity comes from init
description: The customer id comes from `session.init`, which your server set at `sessions.connect`, never from anything the model says; prefetch their data with it in `on_session_start`.
---

Your server decides who the user is and puts their id in `init` when it calls `sessions.connect`. The brain reads it from `session.init` and loads that customer's data in `on_session_start`. No tool takes a customer id from the model.

**Why:** Anything the model supplies is something the user, or a misheard word, can change. A tool that takes `customer_id` as an argument lets the model read another customer's account because the caller said a name, or because it invented a plausible id. `init` is different: it is set by your authenticated backend with the secret `sk_` key, where the browser cannot touch it, and it reaches the brain untouched. It is also the cheapest path: the read happens once, before the greeting, so no tool pays for it during a turn.

**How to apply:** The common case is a database or API read.

1. In your server's connect route, after your own login check, send the id: `init: { customer_id: req.user.id }` ([Connect a session](/build/connect/#from-your-server-with-an-sk_-key)).
2. In `on_session_start`, read `session.init["customer_id"]` and fetch what the call needs: accounts, orders, appointments.
3. Give tools no id parameter. They read what you loaded.
4. Greet from the same data with a fixed template ([The greeting is a fixed line](/rules/fixed-greeting/)).

```python
from typing import Any

from openai import AsyncOpenAI

from voqalize.sdk import Session
from voqalize.sdk.openai import OpenAIBrain, needs_result_now


class Desk(OpenAIBrain):
    def __init__(self, db: Any) -> None:
        super().__init__(
            client=AsyncOpenAI(),
            system_instruction="You help customers with their orders. Say a line with every tool call.",
            model="gpt-6.1-terra",
            reasoning="medium",
        )
        self.db = db
        self.customer_id = ""
        self.name = ""
        self.orders: list[dict[str, Any]] = []

    async def on_session_start(self, session: Session) -> None:
        self.customer_id = str(session.init["customer_id"])
        customer = await self.db.customer(self.customer_id)
        self.name = customer["first_name"]
        self.orders = await self.db.recent_orders(self.customer_id)

    async def greet(self, session: Session) -> str:
        return f"Hi {self.name}, how can I help?"

    @property
    def tools(self):
        return [self.my_orders]

    @needs_result_now
    async def my_orders(self) -> str:
        """The customer's recent orders."""
        if not self.orders:
            return "They have no recent orders."
        return "\n".join(f"{o['placed']}: {o['summary']}, {o['status']}" for o in self.orders)
```

- `init` is stored on the session record and readable by anyone who can read the session. Send ids, never names, numbers or tokens ([Context and history](/build/brain/context/#sessioninit-send-identifiers-not-personal-data)).
- A call with no signed-in user sends no `customer_id`. Read it with `session.init.get(...)` and open as an anonymous session.
- With redial on, `on_session_start` runs again on each new socket of the same call with the same `init`, so the data is reloaded from the same id.
- A database read in `on_session_start` can be slow. Time it: the user hears nothing until it returns, because it runs before the greeting.

Related: [State comes from your backend](/rules/state-from-backend/) · [The model never hears a secret](/rules/no-secrets-to-the-model/) · [Tools return in 20 ms](/rules/tool-budget/) · [Context and history](/build/brain/context/) · [Connect a session](/build/connect/)
