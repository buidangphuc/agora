"""Steps for seller/order_statement.feature (change seller-money-e2e-and-removals)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages import SellerOrderDetailPage
from src.pages import admin_payments_page as ui_payments
from src.pages.admin_payments_page import AdminPaymentsPage
from tests.e2e.flows.auth_flow import session_cookies, sign_in_admin_app
from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _actor, _seller
from tests.e2e.support import audit_support as aud
from tests.e2e.support import plp_support as p
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World


def _dong(amount: int) -> str:
    return f"{amount:,}".replace(",", ".")


def _statement(plp, actor):
    return p.o.post(plp, actor, p.PAYMENT, "GetOrderStatement", {"orderId": plp.orders["order"]})


@given(parsers.parse('"{b}" has received a cash order of "{listing}"'))
def received_cash_order(plp, b, listing):
    buyer = _actor(plp, b)
    order_id = p.o.place_order(plp, buyer, listing, 1, method=p.o.COD)
    plp.orders["order"] = order_id
    p.ship_and_complete(plp, _seller(plp), buyer, order_id)


@when("the seller opens the order in the seller app")
def seller_opens_order(world: World, plp) -> None:
    def received() -> bool:
        resp = _statement(plp, _seller(plp))
        return resp.status_code == 200 and bool((resp.json().get("cash") or {}).get("received"))

    assert ue.wait_until(received, p.SETTLE_WAIT_S), _statement(plp, _seller(plp)).text
    world.context.add_cookies(session_cookies(world.settings, _seller(plp).token))
    SellerOrderDetailPage(world.page).navigate(order_id=plp.orders["order"])


@then(parsers.parse("the page says that {amount:d} in cash was received outside the wallet"))
def page_says_cash(world: World, plp, amount: int) -> None:
    plp.data["cash"] = amount
    page = SellerOrderDetailPage(world.page)
    expect(page.cash_sentence(_dong(amount))).to_be_visible(timeout=timeouts.NAVIGATION)


@then("a payment team member with payment.view reads the same by the id of the order")
def staff_reads_cash(world: World, plp) -> None:
    member = st.create_member_through_gateway(aud.admin_token(world), ["payment.view"])
    sign_in_admin_app(world, member["token"])
    page = AdminPaymentsPage(world.page)
    page.open()
    page.look_up_order(plp.orders["order"])
    expect(page.cash_sentence(_dong(plp.data["cash"]))).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.page.get_by_role("main").get_by_text(ui_payments.NO_ENTRY_TEXT)).to_be_visible()


@then("the statement has no entry and a net of 0")
def statement_is_empty(plp) -> None:
    body = p.o.ok(_statement(plp, _seller(plp)))
    assert int(body["cash"]["received"]) == plp.data["cash"], body
    assert not body.get("entries") and not body.get("totals"), body
    assert int(body.get("net", 0)) == 0, body


@then(parsers.parse('"{b}" gets HTTP 404 for the statement'))
def buyer_gets_nothing(plp, b) -> None:
    resp = _statement(plp, _actor(plp, b))
    assert resp.status_code == 404, f"{resp.status_code} {resp.text[:300]}"
