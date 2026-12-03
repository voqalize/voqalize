"""Realty CRM — the demo's brain route.

Voqalize dials ``/realty_crm?session_id=…`` once per session; the shared
``make_openai_brain_router`` owns the socket and token verification, so this
file only names the demo and its per-session brain factory.
"""

from __future__ import annotations

from openai import AsyncOpenAI
from voqalize_demos.session import make_openai_brain_router

from .brain import RealtyCrmBrain

# The URL segment Voqalize dials; must equal this folder's name.
NAME = "realty_crm"


def build(client: AsyncOpenAI) -> RealtyCrmBrain:
    """A fresh brain for one session, on the shared OpenAI client."""
    return RealtyCrmBrain(client=client)


router = make_openai_brain_router(NAME, build)
