"""Voucher setup shared by the admin voucher screens (change promotion-admin-vouchers).

Black box through the gateway (Connect JSON). Stored state is read back with GetVoucher and the audit
log with QueryAuditLog.
"""

from __future__ import annotations

from datetime import datetime

from pytest_bdd import given, parsers

from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return av.state(world)


def _parse_ts(value: str | None) -> datetime | None:
    if not value:
        return None
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def _norm(voucher: dict) -> dict:
    ends = _parse_ts(voucher.get("endsAt"))
    return {
        "id": voucher.get("id"),
        "code": voucher.get("code"),
        "scope": voucher.get("scope"),
        "discountType": voucher.get("discountType"),
        "discountValue": str(voucher.get("discountValue", "0")),
        "minSpend": str(voucher.get("minSpend", "0")),
        "maxDiscount": str(voucher.get("maxDiscount", "0")),
        "quota": str(voucher.get("quota", "0")),
        "used": str(voucher.get("used", "0")),
        "endsAt": int(ends.timestamp()) if ends else None,
        "active": bool(voucher.get("active", False)),
        "deactivatedAt": voucher.get("deactivatedAt") or None,
    }


def _record(world: World) -> dict:
    st = _x(world)
    stored = av.get_voucher(st["admin"], st["code"])
    assert stored, f"voucher {st['code']} not found"
    st["initial"] = _norm(stored)
    st["voucher"] = stored
    return stored


# ── Givens ───────────────────────────────────────────────────────────────
@given("the seeded admin for the voucher admin checks")
def seeded_admin(world: World) -> None:
    st = _x(world)
    st["admin"] = aud.admin_token(world)
    st["admin_id"] = av.vs.token_sub(st["admin"])
    st["since"] = av.iso(offset_s=-5)


def _new_voucher(world: World, quota: int, used: int, **kw) -> None:
    st = _x(world)
    st["code"] = av.fresh_code()
    voucher = av.create_voucher(st["admin"], st["code"], quota=quota, **kw)
    st["voucher_id"] = voucher["id"]
    if used:
        av.redeem(st["code"], used)
    _record(world)


@given(parsers.parse("an active platform voucher with quota {quota:d} and {used:d} used"))
def active_voucher(world: World, quota: int, used: int) -> None:
    _new_voucher(world, quota, used)


@given("the admin has stopped the voucher")
def admin_has_stopped(world: World) -> None:
    st = _x(world)
    resp = av.deactivate(st["admin"], st["voucher_id"])
    av.voucher_of(resp)
    st["stopped_events"] = av.audit_count(world, st["code"], "voucher.deactivate")
    _record(world)


@given("audit is stopped for the voucher admin checks")
def audit_stopped(world: World) -> None:
    aud.stop_audit(world)


# ── Whens ────────────────────────────────────────────────────────────────


# ── Thens: call outcome ──────────────────────────────────────────────────
