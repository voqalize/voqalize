"""realty_crm's session route: the app's key stays here, and callers are held back.

``sessions.connect`` is faked with httpx's MockTransport; nothing leaves the
process.
"""

from __future__ import annotations

import json
from typing import Any

import httpx
import pytest
from fastapi import FastAPI
from fastapi.testclient import TestClient
from voqalize_demos.discovery import discover

discover()

from voqalize_demos._loaded.realty_crm import routes  # noqa: E402

CONFIG = {
    "key": "pk_test_not_a_key",
    "agent_id": "agent-under-test",
    "origin": "https://app.example",
    "connect_url": "https://signal.example/api/v1/sessions.connect",
}


@pytest.fixture
def app(monkeypatch: pytest.MonkeyPatch) -> TestClient:
    monkeypatch.setattr(routes, "_limit", routes.CallerLimit(routes.PER_CALLER, routes.WINDOW_S))
    api = FastAPI()
    api.include_router(routes.router)
    return TestClient(api)


def fake_connect(
    monkeypatch: pytest.MonkeyPatch, status: int, body: Any, seen: list[httpx.Request]
) -> None:
    real = httpx.AsyncClient

    def handler(request: httpx.Request) -> httpx.Response:
        seen.append(request)
        return httpx.Response(status, json=body)

    monkeypatch.setattr(
        routes.httpx, "AsyncClient", lambda **kw: real(transport=httpx.MockTransport(handler), **kw)
    )


def test_unconfigured_answers_503(app: TestClient, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("REALTY_CRM_MINT", raising=False)
    r = app.post("/realty_crm/session")
    assert r.status_code == 503
    assert r.json() == {"error": "not_configured"}


def test_incomplete_config_answers_503(app: TestClient, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("REALTY_CRM_MINT", json.dumps({"key": "pk_x"}))
    assert app.post("/realty_crm/session").status_code == 503


def test_passes_the_session_through(app: TestClient, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("REALTY_CRM_MINT", json.dumps(CONFIG))
    seen: list[httpx.Request] = []
    fake_connect(monkeypatch, 200, {"session_id": "s-1", "webrtc_url": "https://x"}, seen)
    r = app.post("/realty_crm/session")
    assert r.status_code == 200
    assert r.json() == {"session_id": "s-1", "webrtc_url": "https://x"}
    (sent,) = seen
    assert str(sent.url) == CONFIG["connect_url"]
    assert sent.headers["authorization"] == f"Bearer {CONFIG['key']}"
    assert sent.headers["origin"] == CONFIG["origin"]
    assert json.loads(sent.content) == {"agent_id": CONFIG["agent_id"]}
    assert CONFIG["key"] not in r.text


def test_passes_a_refusal_through(app: TestClient, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("REALTY_CRM_MINT", json.dumps(CONFIG))
    fake_connect(monkeypatch, 403, {"error": "forbidden"}, [])
    r = app.post("/realty_crm/session")
    assert r.status_code == 403
    assert r.json() == {"error": "forbidden"}


def test_holds_back_one_caller_not_another(
    app: TestClient, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setenv("REALTY_CRM_MINT", json.dumps(CONFIG))
    fake_connect(monkeypatch, 200, {"session_id": "s"}, [])
    # The client writes the first hop; the proxy's (the last) is the caller.
    one = {"x-forwarded-for": "10.0.0.9, 203.0.113.1"}
    for _ in range(routes.PER_CALLER):
        assert app.post("/realty_crm/session", headers=one).status_code == 200
    spoofed = {"x-forwarded-for": "10.0.0.10, 203.0.113.1"}
    r = app.post("/realty_crm/session", headers=spoofed)
    assert r.status_code == 429
    assert r.headers["retry-after"] == str(int(routes.WINDOW_S))
    other = {"x-forwarded-for": "203.0.113.2"}
    assert app.post("/realty_crm/session", headers=other).status_code == 200


def test_caller_limit_forgets_after_the_window() -> None:
    now = [0.0]
    limit = routes.CallerLimit(2, 60.0, clock=lambda: now[0])
    assert limit.admit("a") and limit.admit("a")
    assert not limit.admit("a")
    now[0] = 60.0
    assert limit.admit("a")
