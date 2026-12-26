"""Shared helpers for the tracking-ingest-integrity scenarios (area tii-e2e).

Black box through the public gateway edge (`POST /api/track`).
"""

from __future__ import annotations

import base64
import json
import time
import uuid
from typing import Any

import httpx

from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from src.constants import legal_versions as legal
from src.utils import data as fake

PASSWORD = "Sup3r-secret-pass!"


def gateway_url() -> str:
    return get_settings().gateway_url.rstrip("/")


def run_id() -> str:
    return uuid.uuid4().hex[:12]


def view(marker_session: str, **extra: Any) -> dict[str, Any]:
    """A valid view beacon carrying `marker_session` as its session id."""
    body: dict[str, Any] = {
        "type": "view",
        "listingId": f"e2e-tii-{uuid.uuid4().hex[:10]}",
        "sessionId": marker_session,
        "path": "/e2e/tii",
    }
    body.update(extra)
    return body


def post_track(
    body: Any,
    token: str | None = None,
    cookies: dict[str, str] | None = None,
    *,
    personalised: bool | None = None,
) -> httpx.Response:
    """Post beacons as a browser whose visitor agreed to or refused personalisation (None: no choice yet)."""
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    jar = dict(cookies or {})
    if personalised is not None:
        jar["agora_consent"] = f"v=1&a=1&m=0&p={int(personalised)}&ts={int(time.time())}"
    if jar:
        headers["Cookie"] = "; ".join(f"{k}={v}" for k, v in jar.items())
    return httpx.post(f"{gateway_url()}{ep.TRACK}", json=body, headers=headers, timeout=15)


def register_buyer() -> tuple[str, str]:
    """Register a brand new buyer through the gateway; returns (token, user id = JWT sub)."""
    username = fake.unique_username()
    resp = httpx.post(
        f"{gateway_url()}{ep.AUTH_REGISTER}",
        json={"phone": username, "password": PASSWORD, "role": "buyer", **legal.versions()},
        timeout=30,
    )
    resp.raise_for_status()
    token = (resp.json().get("result") or {}).get("token", "")
    assert token, f"register returned no token: {resp.text[:200]}"
    return token, jwt_subject(token)


def jwt_subject(token: str) -> str:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return str(json.loads(base64.urlsafe_b64decode(payload))["sub"])
