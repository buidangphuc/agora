from __future__ import annotations

import httpx

from tests.e2e.support import tax_support as tax
from tests.e2e.support.world import World

COPILOT = "/api/v1/ai/chat-copilot"


def _x(world: World) -> dict:
    return world.state.extra


def _token(subject: str) -> str:
    return f"e2e-{subject}-listing-write-token"


def _post(token: str | None, body: dict) -> httpx.Response:
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    return httpx.post(tax.base_url() + COPILOT, json=body, headers=headers, timeout=30.0)
