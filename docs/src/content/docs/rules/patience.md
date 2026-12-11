---
title: Patience is a trade-off
description: "Lower patience answers sooner and cuts users off more often (at 0, more than half of one customer's turn ends were false); set stt.patience, 0 to 10, for the callers you have."
---

Set `stt.patience`, a scale from 0 to 10, knowing what it buys. Lower answers sooner and ends more turns too early, so the agent starts a reply, then throws it away when the user goes on. Higher waits longer through a pause before answering.

**Why:** Patience is how long the recognizer waits through a pause it is not sure about. When the turn model is confident the user has finished, Voqalize answers at once whatever the setting. At patience 0 on one production agent, more than half of the turn ends were false: the user had not finished, and the model call for that turn was thrown away. Measured on production from 2026-11-03 to 2026-11-06 (small samples), 46% of the brain turns of the agent at patience 0 were cancelled before it spoke, against 12 to 20% for agents on the default. Each of those turns was a reply the user cut short by going on. An early end, which restarts or cuts the agent, is worse for the user than a late one.

**How to apply:**

- Leave patience unset unless you have a reason. Unset takes the deployment's own default.
- Raise it for callers who pause mid-thought: reading out a number, speaking a second language, or answering a question that needs thought.
- Lower it only for fast back-and-forth, and expect restarts. Make actions safe to repeat first ([Survive a cancelled turn](/rules/cancel-safe/)).
- Patience applies at once, including to the pause in progress, so you can raise it for one question and lower it again.

```python
from voqalize.sdk import Brain, Session
from voqalize.sdk.wire import Config, SttConfig


class Intake(Brain):
    async def on_session_start(self, session: Session) -> None:
        await session.configure(Config(stt=SttConfig(patience=6)))

    async def ask_for_number(self, session: Session) -> None:
        # A user reading out digits pauses between groups; wait longer for this answer.
        await session.configure(Config(stt=SttConfig(patience=9)))
```

A value outside 0 to 10 raises `ConfigError` before it is sent. Patience is a scale, not a duration in milliseconds, and what a step is worth in seconds can change without a new SDK.

Related: [Survive a cancelled turn](/rules/cancel-safe/) · [Expect false interruptions](/rules/false-interruptions/) · [Voice and language](/build/voice-and-language/#tune-turn-taking) · [Catalog](/reference/catalog/#turn-taking-settings)
