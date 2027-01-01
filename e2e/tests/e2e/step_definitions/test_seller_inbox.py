# ruff: noqa: F811
"""Binds seller/seller_inbox.feature (feedback-in-apps)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, scenarios, then, when

from src.constants import timeouts
from src.core.base_page import BasePage, goto_streamed
from src.pages import SellerOrderReturnsPage
from tests.e2e.step_definitions.prm_rma_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.prm_rma_steps import prm  # noqa: F401  (fixture)
from tests.e2e.step_definitions.prm_rma_ui_steps import _sign_in
from tests.e2e.support import order_work_support as feed
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.world import World

scenarios("seller/seller_inbox.feature")


@given(parsers.parse('"{b}" has paid an order of the shop'))
def paid_order(prm, b):
    p.seller_with_listing(prm, 500_000, "L")
    prm.orders["order"], _ = p.place_and_pay(prm, p.buyer(prm, b), "L")


@when(parsers.parse('"{b}" cancels the paid order'))
def cancels(prm, b):
    body = {"id": prm.orders["order"], "reason": "e2e"}
    r.ok(r.post(prm, prm.actors[b], r.ORDER, "CancelOrder", body))
    for code in (feed.PLACED_SELLER, feed.CANCELLED_SELLER):
        want = {"code": code, "order_id": prm.orders["order"]}
        assert feed.wait_count(prm, prm.actors["seller"], **want), want


@when(parsers.parse('the seller opens "{entry}" in the seller app'))
def opens_the_inbox(world: World, prm, entry):
    _sign_in(world, prm.actors["seller"])
    goto_streamed(world.page, f"{world.settings.seller_base_url.rstrip('/')}/seller")
    link = world.page.get_by_role("link", name=re.compile(f"^{entry}")).filter(visible=True)
    page: BasePage = SellerOrderReturnsPage(world.page)
    page.wait_until_interactive(link.first)
    link.first.click()
    world.page.wait_for_url("**/seller/notifications", timeout=timeouts.NAVIGATION)


@then("the seller finds one new order and one cancel that names the order")
def finds_both(world: World, prm):
    notices = (
        world.page.get_by_test_id("notification-item")
        .filter(has_text=f"#{prm.orders['order'][:8]}")
        .filter(visible=True)
    )
    for title in ("Đơn hàng mới", "Một đơn của shop đã bị hủy"):
        expect(notices.filter(has_text=title)).to_have_count(1, timeout=timeouts.NAVIGATION)


@then(parsers.parse('the inbox of "{b}" has no notice about the own cancel'))
def buyer_not_told(prm, b):
    found = feed.settle(prm, prm.actors[b], order_id=prm.orders["order"])
    assert [n["code"] for n in found if n.get("code") in feed.CANCELLED_BUYER] == [], found
