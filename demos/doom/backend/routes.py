"""An Audience with Doom: the demo's brain route.

Voqalize dials ``/doom?session_id=…`` once per session; the shared
``make_brain_router`` owns the socket, so this file only names the demo and its
per-session brain factory.
"""

from __future__ import annotations

from google import genai
from voqalize_demos.session import make_brain_router

from .brain import DoomBrain

# The URL segment Voqalize dials; must equal this folder's name.
NAME = "doom"


def build(client: genai.Client) -> DoomBrain:
    """A fresh brain for one session, on the shared Gemini client."""
    return DoomBrain(client=client)


router = make_brain_router(NAME, build)
