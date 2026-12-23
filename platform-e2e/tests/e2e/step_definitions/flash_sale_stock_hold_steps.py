"""Steps of promo/flash_sale_stock_hold.feature (change promotion-flash-stock-hold).

Black box: campaigns are seeded as admin through the gateway; the service-only hold RPCs are
driven by `support/flash_hold_support` (grpcurl from a throwaway container); the stock meter is
read through the gateway `GetFlashSaleStock`; hold rows and expiry go through psql on promotion_db.
"""

from __future__ import annotations

import uuid

from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.models import Listing
from src.utils import data as fake
from tests.e2e.support import flash_hold_support as fh
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _x(world: World) -> dict:
    return world.state.extra


def _seed_listing(world: World) -> tuple[str, str]:
    """A published listing of a fresh seller (one per scenario, so stock is never shared).

    Returns (listing id, seller token)."""
    sf = world.service_factory
    token = sf.auth.register(
        fake.unique_username("flash_hold_seller"), SETTINGS.seed_password, "seller"
    )
    sf.set_token(token)
    listing = Listing(
        title=f"[E2E][FlashHold] {uuid.uuid4().hex[:8]}",
        category_id="cat-electronics",
        price=5_000_000,
        stock=100,
        status="published",
        description="Sản phẩm seed tự động cho Flash-sale stock hold E2E.",
    )
    sf.listing.create_listing(listing)
    return str(listing.listing_id), token


def _seed(
    world: World, cap: int, price: int, starts: str | None = None, ends: str | None = None
) -> None:
    # The owner seeds: an admin CreateCampaign is audited first and fails closed (503) on a stack
    # without the audit service; the owner path is audit-free and is the same CreateCampaign RPC.
    listing_id, seller_token = _seed_listing(world)
    kwargs = {}
    if starts:
        kwargs["starts_at"] = starts
    if ends:
        kwargs["ends_at"] = ends
    campaign_id = fh.seed_flash_campaign(seller_token, listing_id, cap, price, **kwargs)
    _x(world).update(
        fh_listing=listing_id,
        fh_campaign=campaign_id,
        fh_price=price,
        fh_cap=cap,
        fh_seller_token=seller_token,
        fh_reservation=f"e2e-{uuid.uuid4().hex[:12]}:{listing_id}:",
    )


def _ok_body(result: tuple[str, object]) -> dict:
    code, body = result
    assert code == "ok", f"expected an OK call, got {code}: {body}"
    assert isinstance(body, dict)
    return body


# ── Given ────────────────────────────────────────────────────────────────
@given(parsers.parse("a flash campaign with stock cap {cap:d} and sale price {price:d}"))
def flash_campaign(world: World, cap: int, price: int) -> None:
    _seed(world, cap, price)


def _labelled(world: World, label: str) -> str:
    st = _x(world)
    return st.setdefault("fh_labels", {}).setdefault(
        label, f"e2e-{label}-{uuid.uuid4().hex[:8]}:{st['fh_listing']}:"
    )


@given(parsers.parse('the order service holds {qty:d} units under reservation "{label}"'))
def holds_labelled(world: World, qty: int, label: str) -> None:
    st = _x(world)
    body = _ok_body(
        fh.reserve(
            _labelled(world, label), st["fh_campaign"], st["fh_listing"], qty, st["fh_price"]
        )
    )
    assert body.get("reserved") is True, body


@given(parsers.parse('the order service commits reservation "{label}"'))
def commits_labelled(world: World, label: str) -> None:
    assert _ok_body(fh.commit(_labelled(world, label))).get("committed") is True


@given(parsers.parse('the order service releases reservation "{label}"'))
def releases_labelled(world: World, label: str) -> None:
    assert _ok_body(fh.release(_labelled(world, label))).get("released") is True


# ── When ─────────────────────────────────────────────────────────────────
@when(
    "the service principal service-team-order with scope promotion.reserve reserves, commits and releases in turn"
)
def order_service_full_cycle(world: World) -> None:
    st = _x(world)
    rid = st["fh_reservation"]
    st["fh_direct"] = [
        fh.reserve(rid, st["fh_campaign"], st["fh_listing"], 1, st["fh_price"], principal="service"),
        fh.commit(rid, principal="service"),
        fh.release(rid, principal="service"),
    ]  # fmt: skip


# ── Then ─────────────────────────────────────────────────────────────────


@then(parsers.parse("the stock meter shows {remaining:d} remaining of {cap:d}"))
def meter_shows(world: World, remaining: int, cap: int) -> None:
    got = fh.stock(_x(world)["fh_campaign"])
    assert got == {"remaining": remaining, "stock_cap": cap}, got


@then("every direct call returns ok")
def direct_ok(world: World) -> None:
    for got, body in _x(world)["fh_direct"]:
        assert got == "ok", f"expected ok, got {got}: {body}"
