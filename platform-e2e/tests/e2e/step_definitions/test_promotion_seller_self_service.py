"""Binds promo/promotion_seller_self_service.feature (change promotion-seller-self-service, initiative seller-centre).

Black box through the gateway (Connect JSON). Campaigns and vouchers are seeded with the public
create RPCs as the owning seller; the only direct SQL is fixture shaping (an expired voucher).
"""

from __future__ import annotations

import uuid
from typing import Any

import httpx
from pytest_bdd import given, parsers, scenarios, then, when

from src.utils import data as fake
from tests.e2e.support import admin_campaigns_support as ac
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import audit_support as aud
from tests.e2e.support import voucher_scope_support as vs
from tests.e2e.support.world import World

scenarios("promo/promotion_seller_self_service.feature")

_SCHEDULED_WINDOW = {"starts_in_s": 86400 * 2, "ends_in_s": 86400 * 4}


def _x(world: World) -> dict:
    return world.state.extra.setdefault("sss", {})


def _mine(token: str, method: str, body: dict[str, Any] | None = None) -> httpx.Response:
    return ac.gw(token, method, body or {})


def _voucher_gw(token: str | None, method: str, body: dict[str, Any]) -> httpx.Response:
    return av.gw(token, method, body)


def _list_mine(token: str, statuses: list[str] | None = None) -> list[dict]:
    found: list[dict] = []
    cursor = ""
    for _ in range(30):
        body: dict[str, Any] = {"page": {"pageSize": 200, "cursor": cursor}}
        if statuses:
            body["statuses"] = statuses
        resp = _mine(token, "ListMyCampaigns", body)
        assert resp.status_code == 200, f"ListMyCampaigns {resp.status_code}: {resp.text}"
        found.extend(resp.json().get("campaigns") or [])
        cursor = (resp.json().get("page") or {}).get("nextCursor") or ""
        if not cursor:
            break
    return found


def _by_id(items: list[dict], item_id: str) -> dict | None:
    return next((i for i in items if i.get("id") == item_id), None)


def _new_listing(world: World, seller: str) -> str:
    return ac.make_listing(world, seller)


def _ensure_admin(world: World) -> None:
    st = _x(world)
    if "admin" not in st:
        st["admin"] = aud.admin_token(world)
        st["admin_id"] = vs.token_sub(st["admin"])


# ── Givens ───────────────────────────────────────────────────────────────
@given("the self-service sellers A and B, each with a published listing")
def two_sellers(world: World) -> None:
    st = _x(world)
    for tag in ("a", "b"):
        token = world.service_factory.auth.register(
            fake.unique_username(f"sss_{tag}"), world.settings.seed_password, "seller"
        )
        st[f"seller_{tag}"] = token
        st[f"id_{tag}"] = vs.token_sub(token)
        st[f"listing_{tag}"] = ac.make_listing(world, token)


@given("the seeded admin for the self-service checks")
def seeded_admin(world: World) -> None:
    _ensure_admin(world)


@given("a self-service buyer")
def buyer(world: World) -> None:
    st = _x(world)
    st["buyer"] = world.service_factory.auth.register(
        fake.unique_username("sss_buyer"), world.settings.seed_password, "buyer"
    )
    st["buyer_id"] = vs.token_sub(st["buyer"])


@given("seller A has one scheduled and one active campaign and seller B has one campaign")
def campaigns_ab(world: World) -> None:
    st = _x(world)
    st["a_sched"] = ac.seller_campaign(st["seller_a"], st["listing_a"], **_SCHEDULED_WINDOW)
    st["a_active"] = ac.seller_campaign(
        st["seller_a"], _new_listing(world, st["seller_a"]), stock_cap=7
    )
    st["b_camp"] = ac.seller_campaign(st["seller_b"], st["listing_b"])


@given("seller A has an active, a deactivated and an expired shop voucher")
def vouchers_a(world: World) -> None:
    st = _x(world)
    _ensure_admin(world)
    codes = {k: av.fresh_code(f"SSS{k[0].upper()}") for k in ("active", "deactivated", "expired")}
    ids = {k: av.create_voucher(st["seller_a"], c, scope=av.SHOP)["id"] for k, c in codes.items()}
    resp = av.deactivate(st["admin"], ids["deactivated"])
    assert resp.status_code == 200, f"seeding a deactivated voucher failed: {resp.text}"
    av.backdate_end(codes["expired"])
    st["codes"], st["ids"] = codes, ids


def _preview(world: World, code: str) -> dict:
    st = _x(world)
    resp = _voucher_gw(
        st["buyer"],
        "ValidateAndReserve",
        {
            "reservationId": f"preview:{st['buyer_id']}:{uuid.uuid4().hex[:12]}",
            "code": code,
            "buyerId": st["buyer_id"],
            "cartSubtotal": "1000000",
            "sellerId": st["id_a"],
        },
    )
    assert resp.status_code == 200, f"preview: {resp.status_code} {resp.text}"
    return resp.json()


@given("the buyer can preview the active voucher of seller A")
def preview_control(world: World) -> None:
    body = _preview(world, _x(world)["codes"]["active"])
    assert body.get("valid"), f"positive control: the active voucher is not valid: {body}"


# ── Whens ────────────────────────────────────────────────────────────────
@when("seller A lists their own campaigns")
def a_lists(world: World) -> None:
    st = _x(world)
    st["listed"] = _list_mine(st["seller_a"])


@when("seller A deactivates their active shop voucher")
def a_deactivates(world: World) -> None:
    st = _x(world)
    st["resp"] = _voucher_gw(
        st["seller_a"], "DeactivateMyShopVoucher", {"voucherId": st["ids"]["active"]}
    )


# ── Thens: campaigns ─────────────────────────────────────────────────────
@then(
    "the list holds exactly A's scheduled and active campaigns with seller id A, their statuses and stock figures"
)
def exactly_a(world: World) -> None:
    st = _x(world)
    listed = st["listed"]
    assert {c["id"] for c in listed} == {st["a_sched"], st["a_active"]}, listed
    assert all(c.get("sellerId") == st["id_a"] for c in listed), listed
    sched, active = _by_id(listed, st["a_sched"]), _by_id(listed, st["a_active"])
    assert sched["status"] == ac.SCHEDULED and active["status"] == ac.ACTIVE, listed
    assert str(active.get("stockCap")) == "7" and str(active.get("stockSold") or "0") == "0", active
    assert str(sched.get("stockCap")) == "10", sched


@then("the list holds none of seller B's campaigns")
def none_of_b(world: World) -> None:
    st = _x(world)
    assert _by_id(st["listed"], st["b_camp"]) is None, st["listed"]


@then(parsers.parse('the campaign stays "{status}" with no cancelled_at'))
def stays(world: World, status: str) -> None:
    st = _x(world)
    mine = _by_id(_list_mine(st["seller_a"]), st["campaign"])
    assert mine and mine["status"] == status and not mine.get("cancelledAt"), mine


# ── Thens: vouchers ──────────────────────────────────────────────────────
@then("the voucher list holds neither seller B's voucher nor the platform voucher")
def neither(world: World) -> None:
    st = _x(world)
    assert _by_id(st["vlisted"], st["b_voucher"]) is None, st["vlisted"]
    assert _by_id(st["vlisted"], st["p_voucher"]) is None, st["vlisted"]


@then("the voucher response shows active false and a deactivated_at")
def voucher_deactivated(world: World) -> None:
    voucher = av.voucher_of(_x(world)["resp"])
    assert not voucher.get("active"), voucher
    assert voucher.get("deactivatedAt"), voucher


@then("the buyer previewing the voucher gets valid false")
def preview_invalid(world: World) -> None:
    body = _preview(world, _x(world)["codes"]["active"])
    assert not body.get("valid"), f"deactivated voucher still valid: {body}"


# ── Then: gateway edge ───────────────────────────────────────────────────
# ── Admin regression guards ──────────────────────────────────────────────
