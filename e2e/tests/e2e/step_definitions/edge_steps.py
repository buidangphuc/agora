"""Edge route policy + audit access control (port-security-hardening).

Black box through the public gateway (Connect JSON): internal-only RPCs answer 501,
admin-only RPCs are gated by scope, upstream failures leak nothing, signed tokens must
carry exp and sub, and X-Request-Id / Idempotency-Key are validated. Scenario names echo
the spec scenarios of openspec/changes/port-security-hardening so `make spec-check`
matches them.
"""

from __future__ import annotations

import uuid

import httpx

from config.settings import get_settings
from tests.e2e.support.world import World

PASSWORD = "Sup3r-secret-pass!"
AUDIT = "/platform.audit.v1.AuditService"
VOUCHER = "/platform.promotion.v1.VoucherService"
STOCK = 40


def _post(
    path: str, body: dict, token: str | None = None, headers: dict[str, str] | None = None
) -> httpx.Response:
    hdrs = {"Content-Type": "application/json", **(headers or {})}
    if token:
        hdrs["Authorization"] = f"bearer {token}"
    url = f"{get_settings().gateway_url.rstrip('/')}{path}"
    return httpx.post(url, json=body, headers=hdrs, timeout=15)


def _extra(world: World) -> dict:
    return world.state.extra


def _register(world: World, role: str) -> str:
    username = f"e2e_{role}_{uuid.uuid4().hex[:10]}"
    return world.service_factory.auth.register(username, PASSWORD, role=role)


def _admin_token(world: World) -> str:
    from src.utils import get_test_data_manager

    admin = get_test_data_manager().get_user_by_role("admin")
    return world.service_factory.auth.login(admin.username, admin.password)


# ── Givens ───────────────────────────────────────────────────────────────




# ── Internal-only RPCs ───────────────────────────────────────────────────






# ── Audit write ──────────────────────────────────────────────────────────








# ── Admin-only RPCs ──────────────────────────────────────────────────────




# ── Unreachable upstream (destructive) ───────────────────────────────────


# ── Token claims ─────────────────────────────────────────────────────────
# ── Request id / idempotency key ─────────────────────────────────────────
