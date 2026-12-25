"""Steps for cod-refund-abuse: a settlement outside the system, its dispute and the seller flag."""

from __future__ import annotations

from datetime import datetime, timedelta, timezone

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from tests.e2e.step_definitions.dispute_cases_steps import (
    goto,
    open_order_as_buyer,
    sign_in,
    world_of,
)
from tests.e2e.support import dde_support as d
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.oic_order_support import OicWorld, ok, post
from tests.e2e.support.world import World

COD = "PAYMENT_METHOD_COD"
SETTLED = "RETURN_STATUS_SETTLED_OUTSIDE"
OPEN = "SELLER_COD_FLAG_STATUS_OPEN"
AMOUNT = 100_000


def _settle_cash_return(w: OicWorld) -> None:
    buyer, seller = w.actors["buyer"], w.actors["seller"]
    order_id = ol.place(w, buyer, "L", 1, COD)
    ol.ship(w, order_id, seller)
    return_id = r.new_return(w, buyer, order_id, AMOUNT)["id"]
    r.approve(w, seller, return_id)
    ok(r.set_return_status(w, seller, return_id, SETTLED))
    w.orders["order"] = order_id
    w.data["return_id"] = return_id


def _open_flags(w: OicWorld) -> list[dict]:
    """The open flags of the scenario's seller, read over every page."""
    seller, cursor, found = w.actors["seller"], "", []
    while True:
        body = {"status": OPEN, "page": {"cursor": cursor, "pageSize": 100}}
        got = ok(post(w, d.admin(w), o.ORDER, "ListSellerCodFlags", body))
        found += [f for f in got.get("flags", []) if f["sellerId"] == seller.user_id]
        cursor = (got.get("page") or {}).get("nextCursor", "")
        if not cursor:
            return found


@given("a seller who settled the cash return of a buyer outside the system")
def one_settled(world: World) -> None:
    settled_orders(world, 1)


@given(
    parsers.parse("a seller who settled the cash returns of {n:d} orders outside the system"),
)
def settled_orders(world: World, n: int) -> None:
    w = world_of(world)
    p.seller_with_listing(w, 500_000, "L")
    p.buyer(w, "buyer")
    for _ in range(n):
        _settle_cash_return(w)


@when(parsers.parse('the buyer opens the returns of the order and reports "{label}"'))
def buyer_reports(world: World, label: str) -> None:
    open_order_as_buyer(world)
    page = world.page
    page.get_by_role("button", name=label).click()
    page.get_by_test_id("dispute-reason").fill("Tôi chưa nhận được tiền")
    page.get_by_test_id("dispute-submit").click()
    expect(page.get_by_test_id("dispute-item").first).to_contain_text(
        "Đang chờ xử lý", timeout=timeouts.DEFAULT
    )


@then("the admin finds the dispute of that order in the cases screen")
def admin_finds_dispute(world: World) -> None:
    w = world_of(world)
    buyer = w.actors["buyer"]
    body = {"orderId": w.orders["order"]}
    found = ok(post(w, buyer, d.ENGAGEMENT, "ListOrderDisputes", body)).get("disputes", [])
    assert len(found) == 1 and found[0]["returnId"] == w.data["return_id"], found
    sign_in(world, d.admin(w).token)
    goto(world, f"/admin/cases?tab=disputes&dispute={found[0]['id']}")
    expect(world.page.get_by_text(w.orders["order"]).first).to_be_visible(timeout=timeouts.DEFAULT)


@then("the admin suspends that seller")
def admin_suspends(world: World) -> None:
    w = world_of(world)
    until = datetime.now(timezone.utc) + timedelta(days=7)
    seller = w.actors["seller"].user_id
    resp = ue.set_user_status(
        world, seller, "suspended", "fraud", until=until, token=d.admin(w).token
    )
    assert resp.status_code == 200, resp.text


@when("an admin lists the open seller flags")
def admin_lists_flags(world: World) -> None:
    w = world_of(world)
    w.data["flags"] = _open_flags(w)


@then(parsers.parse("the flag of that seller counts {n:d} settled orders"))
def flag_counts(world: World, n: int) -> None:
    flags = world_of(world).data["flags"]
    assert len(flags) == 1, flags
    assert flags[0]["settledCount"] == n and len(flags[0]["settledReturns"]) == n, flags


@when(parsers.parse('the admin dismisses that flag with the note "{note}"'))
def admin_dismisses(world: World, note: str) -> None:
    w = world_of(world)
    body = {
        "id": w.data["flags"][0]["id"],
        "outcome": "SELLER_COD_FLAG_OUTCOME_DISMISSED",
        "note": note,
    }
    ok(post(w, d.admin(w), o.ORDER, "ResolveSellerCodFlag", body))


@then("the seller has no open flag")
def no_open_flag(world: World) -> None:
    assert _open_flags(world_of(world)) == []
