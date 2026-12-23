"""Steps for promo/promotion_admin_vouchers.feature (change promotion-admin-vouchers).

Black box through the gateway (Connect JSON). Holds use the service principal over grpcurl. Stored
state is read back with GetVoucher and the audit log with QueryAuditLog.
"""

from __future__ import annotations

import re
import subprocess
from datetime import datetime
from pathlib import Path

import httpx
from pytest_bdd import given, parsers, then, when

from src.utils import data as fake
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World

_ROOT = Path(__file__).resolve().parents[4]
_GAPS = "docs/frontend/gaps.md"
_REMOVED_GAPS = {"G9", "G10", "G11"}
_GAPS_BASE = "05978392"
_GAPS_AT_BASE = "fe-platform/docs/gaps.md"


def _x(world: World) -> dict:
    return av.state(world)


def _seen(world: World, resp: httpx.Response) -> httpx.Response:
    st = _x(world)
    st["resp"] = resp
    st.setdefault("resps", []).append(resp)
    return resp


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


def _token(world: World, role: str) -> str | None:
    st = _x(world)
    if role == "anonymous":
        return None
    assert role in st, f"no {role} token seeded"
    return st[role]


# ── Givens ───────────────────────────────────────────────────────────────
@given("the seeded admin for the voucher admin checks")
def seeded_admin(world: World) -> None:
    st = _x(world)
    st["admin"] = aud.admin_token(world)
    st["admin_id"] = av.vs.token_sub(st["admin"])
    st["since"] = av.iso(offset_s=-5)


@given(parsers.parse("a registered {role} for the voucher admin checks"))
def registered_role(world: World, role: str) -> None:
    token = world.service_factory.auth.register(
        fake.unique_username(f"av_{role}"), world.settings.seed_password, role
    )
    st = _x(world)
    st[role] = token
    st[f"{role}_id"] = av.vs.token_sub(token)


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


@given("a control reservation of the voucher is accepted")
def control_accepted(world: World) -> None:
    st = _x(world)
    rid, status, body = av.reserve(st["code"])
    assert status == "ok" and body.get("valid"), f"control reservation refused: {status} {body}"
    assert (
        len(av.vs.reservation_rows(rid)) == 1
    ), "reservation rows are not readable for the control"


@given("audit is stopped for the voucher admin checks")
def audit_stopped(world: World) -> None:
    aud.stop_audit(world)


# ── Whens ────────────────────────────────────────────────────────────────


@when("the buyer previews the voucher through the gateway")
def buyer_previews(world: World) -> None:
    st = _x(world)
    resp = av.gw(
        st["buyer"],
        "ValidateAndReserve",
        {
            "reservationId": f"preview:{st['buyer_id']}:{st['code']}",
            "code": st["code"],
            "buyerId": st["buyer_id"],
            "cartSubtotal": "1000000",
        },
    )
    assert resp.status_code == 200, f"preview: {resp.status_code} {resp.text}"
    st["reservation"] = ("ok", resp.json(), None)


# ── Thens: call outcome ──────────────────────────────────────────────────
@then("the call succeeds")
def call_ok(world: World) -> None:
    resp = _x(world)["resp"]
    assert resp.status_code == 200, f"{resp.status_code} {resp.text}"


@then(parsers.parse('the call fails with code "{code}"'))
def call_fails(world: World, code: str) -> None:
    resp = _x(world)["resp"]
    assert av.code_of(resp) == code, f"{resp.status_code} {resp.text}"


# ── Thens: returned and stored voucher ───────────────────────────────────
# ── Thens: audit ─────────────────────────────────────────────────────────
# ── Thens: reservations ──────────────────────────────────────────────────
@then(parsers.parse('the last reservation is refused with reason "{reason}"'))
def reservation_refused(world: World, reason: str) -> None:
    status, body, _ = _x(world)["reservation"]
    assert status == "ok" and body.get("valid") is not True, f"{status} {body}"
    assert body.get("reason") == reason, body


# ── docs ─────────────────────────────────────────────────────────────────
def _rows(text: str) -> dict[str, str]:
    rows: dict[str, str] = {}
    for line in text.splitlines():
        m = re.match(r"^\|\s*(G\d+)\s*\|", line)
        if m:
            rows[m.group(1)] = line
    return rows


def _base_text() -> str:
    proc = subprocess.run(
        ["git", "-C", str(_ROOT), "show", f"{_GAPS_BASE}:{_GAPS_AT_BASE}"],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert proc.returncode == 0, proc.stderr
    return proc.stdout


@given("the gaps document of the change")
def gaps_doc(world: World) -> None:
    st = _x(world)
    st["gaps_now"] = (_ROOT / _GAPS).read_text("utf-8")
    st["gaps_base"] = _base_text()


@then("the gaps document has no row whose id is G9, G10 or G11")
def gaps_removed(world: World) -> None:
    st = _x(world)
    assert _REMOVED_GAPS <= set(
        _rows(st["gaps_base"])
    ), "control: the base document must list G9, G10, G11"
    assert not (_REMOVED_GAPS & set(_rows(st["gaps_now"]))), sorted(
        _REMOVED_GAPS & set(_rows(st["gaps_now"]))
    )


@then("rows G9, G10 and G11 are removed from the base and no row is added")
def gaps_removed_only(world: World) -> None:
    st = _x(world)
    base, now = _rows(st["gaps_base"]), _rows(st["gaps_now"])
    assert _REMOVED_GAPS <= set(base) - set(now), sorted(_REMOVED_GAPS - (set(base) - set(now)))
    assert not set(now) - set(base), sorted(set(now) - set(base))


@then("every other row is byte-identical and every row has the table format of the header")
def gaps_identical(world: World) -> None:
    st = _x(world)
    base, now = _rows(st["gaps_base"]), _rows(st["gaps_now"])
    for gid, line in now.items():
        assert base.get(gid) == line, f"row {gid} changed"
    lines = st["gaps_now"].splitlines()
    header = next(line for line in lines if line.startswith("| ID"))
    cells = header.count("|")
    for line in lines:
        if line.startswith("|"):
            assert line.count("|") == cells, f"malformed table row: {line[:80]}"
