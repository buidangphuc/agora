"""UI steps for seller-fee-breakdown-ui (initiative monetization).

Setup goes through the gateway (the `plp` world of psc_steps: real shop, voucher, buyer, online
payment and refund flows); the browser is signed in by injecting the actor's session cookie.
The card is located by its title; its rows by the amounts they carry, since the spec fixes the
title, the amounts, the rate and the two messages but no row label.
"""

from __future__ import annotations

import re

from playwright.sync_api import Locator, expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from src.pages import SellerOrderDetailPage
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.psc_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.psc_steps import _facts, _principal
from tests.e2e.support.world import World

CARD_TITLE = "Đối soát thanh toán"
AMOUNT = re.compile(r"₫\s*([\d.]+)")


def _sign_in(world: World, actor) -> None:
    world.context.clear_cookies()
    world.context.add_cookies(session_cookies(world.settings, actor.token))
    world.service_factory.set_token(actor.token)


def _order_id(plp) -> str:
    return plp.orders["order"]


def _open_order(world: World, plp) -> SellerOrderDetailPage:
    page = world.navigate_to(PageName.SELLER_ORDER_DETAIL, order_id=_order_id(plp))
    assert isinstance(page, SellerOrderDetailPage)
    return page


def _card(world: World, marker: str = "₫") -> Locator:
    title = f"//*[normalize-space(text())='{CARD_TITLE}']"
    return world.page.locator(f"xpath={title}/ancestor::*[contains(., '{marker}')][1]").first


def _amounts(text: str) -> list[int]:
    return sorted(int(m.replace(".", "")) for m in AMOUNT.findall(text))


@when("the seller opens the order page in the seller app")
def seller_opens_order(world: World, plp) -> None:
    _sign_in(world, _principal(plp, "the seller"))
    _open_order(world, plp)


@then(
    parsers.parse(
        "the settlement card lists the credit, commission {commission:d} labelled "
        '"{rate}", returned {reversed_:d}, deducted {deducted:d} and the net'
    )
)
def card_lists_breakdown(world: World, plp, commission, rate, reversed_, deducted) -> None:
    credit = _facts(plp)["credit"]
    net = credit - commission + reversed_ - deducted
    card = _card(world)
    expect(card).to_contain_text(rate, timeout=timeouts.NAVIGATION)
    expect(card).to_contain_text(f"{net:,}".replace(",", "."), timeout=timeouts.DEFAULT)
    assert _amounts(card.inner_text()) == sorted(
        [credit, commission, reversed_, deducted, net]
    ), card.inner_text()
