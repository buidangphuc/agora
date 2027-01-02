"""UI steps for payment-refund-model / seller-return-refund-ui (area prm-rma).

Setup goes through the gateway (the `prm` world of prm_rma_steps, real distinct users); the
browser is signed in by injecting the actor's session cookie. Every click on a client control
waits for hydration first (`BasePage.wait_until_interactive`), never a sleep.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.core.base_page import goto_streamed
from src.pages import SellerOrderReturnsPage
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.prm_rma_steps import (  # noqa: F401
    _order,
    _rid,
    _seller,
    any_step,
    prm,
)
from tests.e2e.support.world import World

_ACTIONS = {
    "Duyệt": "approve",
    "Từ chối": "reject",
    "Hoàn tiền": "refund",
    "Đã trả": "cash-paid",
}
_BADGES = {"Đã chấp nhận hoàn": re.compile("Đã chấp nhận hoàn|Đang chuyển tiền|Tiền đã về")}


def _sign_in(world: World, actor) -> None:
    world.context.clear_cookies()
    world.context.add_cookies(session_cookies(world.settings, actor.token))
    world.service_factory.set_token(actor.token)


def _returns_page(world: World) -> SellerOrderReturnsPage:
    page = world.get_page(PageName.SELLER_ORDER_RETURNS)
    assert isinstance(page, SellerOrderReturnsPage)
    return page


@any_step("the seller opens the returns tab of the order")
def seller_opens_returns(world: World, prm) -> None:  # noqa: F811
    _sign_in(world, _seller(prm))
    page = world.navigate_to(PageName.SELLER_ORDER_RETURNS, order_id=_order(prm))
    expect(page.section).to_be_visible(timeout=timeouts.NAVIGATION)


@any_step(parsers.parse('"{b}" opens the returns tab of the order'))
def buyer_opens_returns(world: World, prm, b) -> None:  # noqa: F811
    _sign_in(world, prm.actors[b])
    goto_streamed(
        world.page,
        f"{world.settings.base_url}/account/orders/{_order(prm)}?tab=returns",
    )
    prm.data["buyer_page"] = True


@any_step(parsers.re(r"the seller reloads the page|the page is reloaded"))
def reload_page(world: World) -> None:
    world.page.reload(wait_until="domcontentloaded")


@when(parsers.parse('the seller clicks "{label}" on the return "{name}"'))
def click_action(world: World, prm, label, name) -> None:  # noqa: F811
    page = _returns_page(world)
    page.click_action(_rid(prm, name), _ACTIONS[label])
    if _ACTIONS[label] == "approve":
        page.confirm_approve()


@when(parsers.parse('the seller clicks "Hoàn tiền" on the return "{name}" and confirms'))
def click_refund_and_confirm(world: World, prm, name) -> None:  # noqa: F811
    page = _returns_page(world)
    page.click_action(_rid(prm, name), "refund")
    page.confirm_refund()


@when(parsers.parse('the seller clicks "Đã trả" on the return "{name}" and confirms'))
def click_paid_and_confirm(world: World, prm, name) -> None:  # noqa: F811
    page = _returns_page(world)
    rid = _rid(prm, name)
    page.click_action(rid, "cash-paid")
    page.confirm_cash_paid()
    expect(page.cash_state(rid)).to_contain_text(
        "Chờ người mua xác nhận", timeout=timeouts.NAVIGATION
    )


# re, not parse: the action list may be empty (""), which parse's {field} never matches;
# registered as Given too because a scenario uses it as a precondition
_READS_AND_OFFERS = parsers.re(
    r'the return "(?P<name>[^"]+)" reads "(?P<label>[^"]+)" and offers the actions "(?P<actions>[^"]*)"'
)


@given(_READS_AND_OFFERS)
@then(_READS_AND_OFFERS)
def reads_and_offers(world: World, prm, name, label, actions) -> None:  # noqa: F811
    page = _returns_page(world)
    rid = _rid(prm, name)
    expect(page.status(rid)).to_contain_text(_BADGES.get(label, label), timeout=timeouts.NAVIGATION)
    want = {_ACTIONS[a.strip()] for a in actions.split(",") if a.strip()}
    for action in _ACTIONS.values():
        button = page.action(rid, action)
        if action in want:
            expect(button).to_be_visible(timeout=timeouts.DEFAULT)
        else:
            expect(button).to_have_count(0, timeout=timeouts.DEFAULT)


@then(parsers.parse('the return "{name}" reads "{label}" on the buyer\'s page'))
def buyer_reads(world: World, prm, name, label) -> None:  # noqa: F811
    statuses = world.get_page(PageName.ORDER_DETAIL).return_statuses
    expect(statuses.first).to_contain_text(_BADGES.get(label, label), timeout=timeouts.NAVIGATION)


@then(parsers.parse('the buyer\'s page has no "{label}" button'))
def buyer_no_refund(world: World, label) -> None:
    page = world.get_page(PageName.ORDER_DETAIL)
    expect(page.return_refund_buttons).to_have_count(0)
    expect(world.page.get_by_test_id("undo-action-refund")).to_have_count(0)
