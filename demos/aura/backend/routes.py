"""Aura Bank Support — the demo's own FastAPI brain route.

Voqalize dials `/aura?session_id=…` once per session (the inbound path); the
shared `make_openai_brain_router` owns the socket lifecycle and token verification, so
this file only names the demo and its per-session brain factory. This is the whole
backend surface a demo contributes — discovered and mounted by the umbrella.
"""

from __future__ import annotations

from openai import AsyncOpenAI
from voqalize_demos.session import make_openai_brain_router

from .brain import AuraBrain

# The URL segment Voqalize dials; must equal this folder's name.
NAME = "aura"


def build(client: AsyncOpenAI) -> AuraBrain:
    """Build a fresh brain for one session from the shared OpenAI client."""
    return AuraBrain(client=client)


router = make_openai_brain_router(NAME, build)
