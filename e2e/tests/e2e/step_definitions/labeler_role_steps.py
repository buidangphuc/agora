"""identity/labeler_role.feature (change eval-labeler-role, capability identity-labeler-role).

CreateLabeler and GetUserConsent are called on identity over internal gRPC (grpcurl on the stack
network, principal in `x-principal-*` metadata); Register, Login, ChangePassword, RefreshSession, ListUsers
and QueryAuditLog go through the gateway. See `labeler_role_support` for the reads that go around the edge.
"""

from __future__ import annotations

import time


from tests.e2e.support import audit_support as aud
from tests.e2e.support import labeler_role_support as lr
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

NEW_PASSWORD = "Lbl-new-pass-1"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("lr", {"users": {}, "principals": {}})


def _admin_token(world: World) -> str:
    x = _x(world)
    if "admin_token" not in x:
        x["admin_token"] = ue.admin_token(world)
    return x["admin_token"]


def _admin_principal(world: World) -> lr.Principal:
    return lr.principal_of(_admin_token(world))


def _create(world: World, username: str | None = None) -> dict:
    name = username or lr.fresh_username()
    code, data = lr.create_labeler(_admin_principal(world), name)
    assert code == "ok", f"CreateLabeler({name}) -> {code}: {str(data)[:300]}"
    return {
        "username": name,
        "id": data["userId"],
        "otp": data["oneTimePassword"],
        "password": data["oneTimePassword"],
    }


def _replace_password(user: dict) -> None:
    first = lr.gw_login(user["username"], user["otp"])
    assert (
        first["status"] == 200
    ), f"first login failed: {first['status']} {first['resp'].text[:300]}"
    resp = lr.change_password(first["token"], user["id"], user["otp"], NEW_PASSWORD)
    assert resp.status_code == 200, f"ChangePassword failed: {resp.status_code} {resp.text[:300]}"
    user["password"] = NEW_PASSWORD


def _ready_labeler(world: World) -> dict:
    x = _x(world)
    if "ready_labeler" not in x:
        user = _create(world)
        _replace_password(user)
        again = lr.gw_login(user["username"], user["password"])
        assert again["status"] == 200, again["resp"].text[:300]
        user["token"] = again["token"]
        x["ready_labeler"] = user
    return x["ready_labeler"]


def _principal(world: World, who: str) -> lr.Principal | None:
    x = _x(world)
    if who == "anonymous":
        return None
    if who in lr.SERVICE_PRINCIPALS:
        return lr.SERVICE_PRINCIPALS[who]
    if who == "admin":
        return _admin_principal(world)
    if who == "labeler":
        return lr.principal_of(_ready_labeler(world)["token"])
    if who in ("buyer", "seller"):
        key = f"principal_{who}"
        if key not in x:
            x[key] = ue.register_user(who, f"lr_{who}")
        return lr.principal_of(x[key]["token"])
    raise AssertionError(f"unknown principal {who!r}")




def _snapshot(world: World) -> None:
    x = _x(world)
    x["labelers_before"] = lr.labeler_row_count()
    try:
        x["audit_before"] = lr.all_labeler_create_count(world)
    except aud.AuditUnavailable:
        x["audit_before"] = None
    x["call_epoch"] = time.time() - 1








# ── registration and role tokens ─────────────────────────────────────────────


# ── CreateLabeler ────────────────────────────────────────────────────────────
















# ── forced change ────────────────────────────────────────────────────────────


















# ── audit ────────────────────────────────────────────────────────────────────






# ── consent read ─────────────────────────────────────────────────────────────
def _consent(world: World, who: str, user_id: str, purpose: str) -> tuple[str, dict]:
    x = _x(world)
    x["principal"] = who
    return lr.get_user_consent(_principal(world, who), user_id, f"CONSENT_PURPOSE_{purpose}")


# ── service-only scopes ──────────────────────────────────────────────────────
# ── non-gating NFR ───────────────────────────────────────────────────────────
