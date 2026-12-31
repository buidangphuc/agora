"""Binds order/goodwill_refund.feature (goodwill-refunds)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, scenarios, then, when

from src.constants import PageName, timeouts
from src.pages.admin_payments_page import AdminPaymentsPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.step_definitions.dispute_cases_steps import open_order_as_buyer, world_of
from tests.e2e.support import audit_support as aud
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support import staff_support as st
from tests.e2e.support.oic_order_support import ORDER, ok, post
from tests.e2e.support.world import World

scenarios("order/goodwill_refund.feature")

COD = "PAYMENT_METHOD_COD"


def _claims(w) -> list[dict]:
    body = {"orderId": w.orders["order"]}
    return ok(post(w, w.actors["buyer"], ORDER, "ListOrderReturns", body)).get("returns", [])


@given("a completed cash order of a buyer")
def completed_cash_order(world: World) -> None:
    w = world_of(world)
    seller = p.seller_with_listing(w, 500_000, "L")
    buyer = p.buyer(w, "buyer")
    order_id = ol.place(w, buyer, "L", 1, COD)
    p.ship_and_complete(w, seller, buyer, order_id)
    w.orders["order"] = order_id


@given("a staff member with order.view, payment.view and payment.refund")
def staff_member(world: World) -> None:
    st.bag(world)["refunder"] = st.create_member_through_gateway(
        aud.admin_token(world), ["order.view", "payment.view", "payment.refund"]
    )


@when(parsers.parse("the staff member refunds {goods:d} of the goods on the order page"))
def refund_on_the_order_page(world: World, goods: int) -> None:
    sign_in_admin_app(world, st.bag(world)["refunder"]["token"])
    order_id = world_of(world).orders["order"]
    world.page.goto(admin_url(world, f"/admin/orders/{order_id}"), wait_until="domcontentloaded")
    AdminPaymentsPage(world.page).refund(goods, "Giao hàng trễ")


@then(parsers.parse('the buyer reads "{text}" on the returns of the order'))
def buyer_reads_the_claim(world: World, text: str) -> None:
    world.context.clear_cookies()
    open_order_as_buyer(world)
    section = world.page.get_by_test_id("return-section").filter(visible=True)
    expect(section.get_by_text(text).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(section.get_by_test_id("return-cash-state")).to_be_visible(timeout=timeouts.DEFAULT)


@when("the seller reports the cash of the goodwill refund as paid")
def seller_reports(world: World) -> None:
    w = world_of(world)
    claims = _claims(w)
    assert [c.get("kind") for c in claims] == ["RETURN_KIND_REFUND_ONLY"], claims
    ok(r.report_cash_paid(w, w.actors["seller"], claims[0]["id"]))


@when("the buyer confirms in the browser that the cash arrived")
def buyer_confirms(world: World) -> None:
    open_order_as_buyer(world)
    page = world.get_page(PageName.ORDER_DETAIL)
    expect(page.return_cash_state).to_contain_text(
        "Người bán báo đã trả", timeout=timeouts.NAVIGATION
    )
    page.confirm_cash_received()


@then("the claim of the goodwill refund is done")
def claim_is_done(world: World) -> None:
    claims = _claims(world_of(world))
    assert [c.get("moneyState") for c in claims] == ["UNDO_MONEY_STATE_CASH_DONE"], claims
