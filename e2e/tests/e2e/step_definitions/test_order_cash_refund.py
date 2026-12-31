"""Binds order/cash_refund.feature (undo-record / cash-refund-claims)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, scenarios, then, when

from src.constants import PageName, timeouts
from tests.e2e.step_definitions.prm_rma_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.prm_rma_ui_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.prm_rma_ui_steps import _returns_page, _rid
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.world import World

scenarios("order/cash_refund.feature")


@given(
    parsers.parse(
        'a seller and "{b}" with the return "{name}" of {amount:d} on a cash-on-delivery order'
    )
)
def cash_return(prm, b: str, name: str, amount: int) -> None:  # noqa: F811
    p.seller_with_listing(prm, 500_000, "L")
    buyer = p.buyer(prm, b)
    order_id = ol.place(prm, buyer, "L", 1, "PAYMENT_METHOD_COD")
    ol.ship(prm, order_id, prm.actors["seller"])
    prm.orders["order"] = order_id
    prm.data["returns"][name] = r.new_return(prm, buyer, order_id, amount)["id"]


@when("the buyer confirms that the cash arrived")
def buyer_confirms(world: World) -> None:
    page = world.get_page(PageName.ORDER_DETAIL)
    expect(page.return_cash_state).to_contain_text(
        "Người bán báo đã trả", timeout=timeouts.NAVIGATION
    )
    page.confirm_cash_received()


@then(parsers.parse('the buyer reads "{text}" and has no button for the cash'))
def buyer_cash_done(world: World, text: str) -> None:
    page = world.get_page(PageName.ORDER_DETAIL)
    expect(page.return_cash_state).to_contain_text(text, timeout=timeouts.NAVIGATION)
    expect(page.return_cash_received).to_have_count(0)


@then(
    parsers.parse('the seller reads "{text}" on the return "{name}" and it offers the actions ""')
)
def seller_cash_done(world: World, prm, text: str, name: str) -> None:  # noqa: F811
    page = _returns_page(world)
    rid = _rid(prm, name)
    expect(page.cash_state(rid)).to_contain_text(text, timeout=timeouts.NAVIGATION)
    for action in ("approve", "reject", "refund", "cash-paid"):
        expect(page.action(rid, action)).to_have_count(0)
