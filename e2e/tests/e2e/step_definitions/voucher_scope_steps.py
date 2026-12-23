"""Steps of promo/voucher_scope.feature (change promotion-voucher-scope).

Black box: vouchers are seeded through the gateway CreateVoucher (shop voucher as a seller, platform
voucher as admin); ValidateAndReserve is driven by `support/voucher_scope_support` (grpcurl from a
throwaway container); holds are read from voucher_reservations in promotion_db through psql.
"""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.utils import data as fake
from tests.e2e.support import audit_support as aud
from tests.e2e.support import voucher_scope_support as vs
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _x(world: World) -> dict:
    return world.state.extra


def _ok(result: tuple[str, object]) -> dict:
    code, body = result
    assert code == "ok", f"expected an OK call, got {code}: {body}"
    assert isinstance(body, dict)
    return body


def _record(world: World, key: str, result: tuple[str, object]) -> None:
    st = _x(world)
    st[key] = result
    st["vs_rids"][key] = st["vs_last_rid"]


def _reserve(world: World, key: str, code: str, subtotal: int, seller_id: str = "", principal: str = "service",
             rid: str | None = None) -> None:  # fmt: skip
    st = _x(world)
    st.setdefault("vs_rids", {})
    st["vs_last_rid"] = rid or vs.fresh_reservation()
    _record(
        world, key, vs.validate_and_reserve(code, st["vs_last_rid"], subtotal, seller_id, principal)
    )


# ── Given ────────────────────────────────────────────────────────────────


@given(parsers.parse("a platform voucher with minimum spend {min_spend:d}"))
def platform_voucher(world: World, min_spend: int) -> None:
    admin = aud.admin_token(world)
    _x(world)["vs_code"] = vs.seed_platform_voucher(
        admin, vs.fresh_code("VSPLAT"), min_spend=min_spend
    )


@given("a registered voucher buyer")
def voucher_buyer(world: World) -> None:
    token = world.service_factory.auth.register(
        fake.unique_username("vscope_buyer"), SETTINGS.seed_password, "buyer"
    )
    _x(world).update(vs_buyer_token=token, vs_buyer_id=vs.token_sub(token))


# ── When ─────────────────────────────────────────────────────────────────
@when("the buyer reserves the platform voucher under their own preview namespace")
def buyer_own_preview(world: World) -> None:
    st = _x(world)
    rid = f"preview:{st['vs_buyer_id']}:{vs.fresh_reservation('own')}"
    _reserve(world, "first", st["vs_code"], 100000, principal=f"user:{st['vs_buyer_id']}", rid=rid)


# ── Then ─────────────────────────────────────────────────────────────────
def _assert_valid(body: dict) -> None:
    assert body.get("valid") is True, body
    assert not body.get("reason"), body


@then(parsers.parse('the reserve is valid with scope "{scope}" and no seller'))
def valid_with_scope_no_seller(world: World, scope: str) -> None:
    body = _ok(_x(world)["first"])
    _assert_valid(body)
    assert vs.scope_of(body) == scope, body
    assert vs.seller_of(body) == "", body


@then("no hold exists for the buyer's preview reservation")
def no_preview_reservation(world: World) -> None:
    rid = _x(world)["vs_rids"]["first"]
    assert vs.reservation_rows(rid) == [], vs.reservation_rows(rid)
