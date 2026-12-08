"""Realty CRM — the demo's brain route, and the session route its app calls.

Voqalize dials ``/realty_crm?session_id=…`` once per session; the shared
``make_openai_brain_router`` owns the socket and token verification.

The app (voqalize-flutter's ``example/``) holds no Voqalize key, so it POSTs
``/realty_crm/session`` here and connects with the answer: this route is the
backend a real app would have, asking ``sessions.connect`` for one session with
a key that stays on the server. ``REALTY_CRM_MINT`` configures it, a JSON object
with ``key`` (the agent's key), ``agent_id``, ``connect_url`` (the environment's
``sessions.connect``) and, for a publishable key, ``origin`` (one on the key's
list). Without it the route answers 503, which is the state of every
environment that does not run the app.

Anyone who finds the URL can start a session with the agent, as anyone can on a
web demo's page, so each caller is held to a few sessions a minute.
"""

from __future__ import annotations

import json
import os
import time
from collections import defaultdict, deque

import httpx
from fastapi import Request
from fastapi.responses import JSONResponse
from loguru import logger
from openai import AsyncOpenAI
from voqalize_demos.session import make_openai_brain_router

from .brain import RealtyCrmBrain

# The URL segment Voqalize dials; must equal this folder's name.
NAME = "realty_crm"

#: Sessions one caller may start in WINDOW_S: a call, a few retries and a redial.
PER_CALLER = 6
WINDOW_S = 60.0


def build(client: AsyncOpenAI) -> RealtyCrmBrain:
    """A fresh brain for one session, on the shared OpenAI client."""
    return RealtyCrmBrain(client=client)


def mint_config() -> dict[str, str] | None:
    """``REALTY_CRM_MINT`` read, or None when it is unset or lacks a field."""
    raw = os.environ.get("REALTY_CRM_MINT", "").strip()
    if not raw:
        return None
    try:
        cfg = json.loads(raw)
    except ValueError:
        logger.error("realty_crm: REALTY_CRM_MINT is not JSON")
        return None
    if not all(isinstance(cfg.get(k), str) and cfg[k] for k in ("key", "agent_id", "connect_url")):
        logger.error("realty_crm: REALTY_CRM_MINT needs key, agent_id and connect_url")
        return None
    return cfg


class CallerLimit:
    """At most ``limit`` admissions per caller in any ``window`` seconds."""

    def __init__(self, limit: int, window: float, clock=time.monotonic) -> None:
        self.limit, self.window, self.clock = limit, window, clock
        self.seen: dict[str, deque[float]] = defaultdict(deque)

    def admit(self, caller: str) -> bool:
        now = self.clock()
        q = self.seen[caller]
        while q and now - q[0] >= self.window:
            q.popleft()
        if not q:
            self.seen.pop(caller, None)
            q = self.seen[caller]
        if len(q) >= self.limit:
            return False
        q.append(now)
        return True


def caller_of(request: Request) -> str:
    """The caller's address: the last X-Forwarded-For hop, which the node's
    Caddy appends (earlier hops are the client's to write), else the peer."""
    hops = [h.strip() for h in request.headers.get("x-forwarded-for", "").split(",") if h.strip()]
    if hops:
        return hops[-1]
    return request.client.host if request.client else "unknown"


router = make_openai_brain_router(NAME, build)
_limit = CallerLimit(PER_CALLER, WINDOW_S)


@router.post("/" + NAME + "/session")
async def session(request: Request) -> JSONResponse:
    """One session for the app: ``sessions.connect``'s answer, as it came."""
    cfg = mint_config()
    if cfg is None:
        return JSONResponse({"error": "not_configured"}, status_code=503)
    if not _limit.admit(caller_of(request)):
        return JSONResponse(
            {"error": "rate_limited"}, status_code=429, headers={"Retry-After": str(int(WINDOW_S))}
        )
    headers = {"Authorization": f"Bearer {cfg['key']}"}
    if cfg.get("origin"):
        headers["Origin"] = cfg["origin"]
    try:
        async with httpx.AsyncClient(timeout=20) as http:
            answer = await http.post(
                cfg["connect_url"], json={"agent_id": cfg["agent_id"]}, headers=headers
            )
    except httpx.HTTPError as e:
        logger.warning("realty_crm: sessions.connect unreachable: {}", e)
        return JSONResponse({"error": "upstream_unreachable"}, status_code=502)
    try:
        body = answer.json()
    except ValueError:
        body = {"error": "upstream_not_json"}
    if answer.status_code == 200:
        logger.info("realty_crm: minted session {}", body.get("session_id"))
    else:
        logger.warning("realty_crm: sessions.connect answered {}", answer.status_code)
    return JSONResponse(body, status_code=answer.status_code)
