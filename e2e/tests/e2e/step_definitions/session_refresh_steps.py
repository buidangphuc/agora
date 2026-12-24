"""Session refresh (change: identity-session-refresh), driven through the gateway only.

AuthService.RefreshSession is public: calls carry no Authorization header. Responses are
Connect JSON (`result.token`, `result.refreshToken`, `result.refreshExpiresAt`); failures are
HTTP 401 with Connect code `unauthenticated`.
"""

from __future__ import annotations

import re

import httpx

from config.settings import get_settings
from src.utils import data as fake
from tests.e2e.support.world import World

SETTINGS = get_settings()

AUTH_REFRESH = "/platform.identity.v1.AuthService/RefreshSession"
TOKEN_RE = re.compile(r"^[A-Za-z0-9_-]{43}$")


def _post(endpoint: str, body: dict, token: str | None = None) -> httpx.Response:
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    return httpx.post(
        f"{SETTINGS.gateway_url.rstrip('/')}{endpoint}", json=body, headers=headers, timeout=15
    )


def _refresh(refresh_token: str) -> httpx.Response:
    return _post(AUTH_REFRESH, {"refreshToken": refresh_token})


def _result(resp: httpx.Response) -> dict:
    assert resp.status_code == 200, f"expected 200, got {resp.status_code}: {resp.text[:300]}"
    return resp.json().get("result") or {}








def _new_buyer(world: World) -> tuple[str, str]:
    username = fake.unique_username("refresh")
    world.state.extra["username"] = username
    world.state.extra["password"] = SETTINGS.seed_password
    return username, SETTINGS.seed_password
































