"""Password reset privacy and session revocation on password change (change: identity-session-integrity).

The gateway does not route RequestPasswordReset, so it is driven with `grpcurl` against identity
from a throwaway container on the stack network (public RPC, no principal headers). Login, ChangePassword
and RefreshSession go through the gateway; ChangePassword needs the caller's bearer token. Gateway
responses are Connect JSON (`result.*`); failures are HTTP 401 with code `unauthenticated`.
"""

from __future__ import annotations

import base64
import json

import httpx

from config.settings import get_settings
from src.constants import gateway_endpoints as ep

SETTINGS = get_settings()

AUTH = "/platform.identity.v1.AuthService/"
REFRESH = AUTH + "RefreshSession"


def _post(endpoint: str, body: dict, token: str | None = None) -> httpx.Response:
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    return httpx.post(
        f"{SETTINGS.gateway_url.rstrip('/')}{endpoint}", json=body, headers=headers, timeout=15
    )


def _subject(token: str) -> str:
    part = token.split(".")[1]
    part += "=" * (-len(part) % 4)
    return json.loads(base64.urlsafe_b64decode(part))["sub"]


def _login(username: str, password: str) -> dict:
    resp = _post(ep.AUTH_LOGIN, {"username": username, "password": password})
    assert resp.status_code == httpx.codes.OK, f"login {resp.status_code}: {resp.text[:300]}"
    return resp.json().get("result") or {}










