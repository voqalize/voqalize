"""Run Emily's Honeywell brain on your own machine, over Cortex.

The agent's ``sk_`` and the relay's URL come from ``create_agent_credentials``;
the model is OpenAI's, so ``OPENAI_API_KEY`` must be set too. ``run-local.sh``
reads the first two from ``backend/.env`` and the key from the platform's ``.env``.

    cd demos
    VOQALIZE_AGENT_SECRET=sk_... VOQALIZE_CORTEX_URL=wss://... OPENAI_API_KEY=... \\
        uv run python -m honeywell.backend.dev_cortex
"""

from __future__ import annotations

import asyncio
import os

from openai import AsyncOpenAI

from voqalize.sdk import serve

from .brain import HoneywellBrain


def main() -> None:
    secret = os.environ.get("VOQALIZE_AGENT_SECRET", "")
    url = os.environ.get("VOQALIZE_CORTEX_URL", "")
    key = os.environ.get("OPENAI_API_KEY", "")
    if not (secret and url and key):
        raise SystemExit("set VOQALIZE_AGENT_SECRET, VOQALIZE_CORTEX_URL and OPENAI_API_KEY")
    client = AsyncOpenAI(api_key=key)
    asyncio.run(
        serve(lambda: HoneywellBrain(client=client), api_key=secret, cortex_url=url, version="dev")
    )


if __name__ == "__main__":
    main()
