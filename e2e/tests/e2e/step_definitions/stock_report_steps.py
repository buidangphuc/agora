"""Steps for seller-stock-report. Data through the gateway with new users of this scenario."""

from __future__ import annotations

import time

import pytest
from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.core.base_page import wait_streamed
from src.pages.seller_analytics_page import SellerAnalyticsPage
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_support as p
from tests.e2e.support.apps import app_url
from tests.e2e.support.oic_order_support import OicWorld, ok, post
from tests.e2e.support.world import World

ANALYTICS = "/platform.analytics.v1.AnalyticsQueryService"
REPORT_WAIT_S = 60.0


@pytest.fixture
def stk():
    return OicWorld()


@given(
    parsers.parse(
        "a new seller with a published listing of stock {first:d} and one of stock {other:d}"
    )
)
def seller_with_two_listings(stk, first, other):
    seller = o.register(stk, "seller", "seller")
    o.create_listing(stk, "first", seller, first)
    o.create_listing(stk, "other", seller, other)


@when("a buyer checks out the only unit of the first listing")
def checks_out(stk):
    o.place_order(stk, p.buyer(stk), "first", 1)


def _report(w: OicWorld) -> dict:
    seller = w.actors["seller"]
    return ok(post(w, seller, ANALYTICS, "GetStockReport", {"sellerId": seller.user_id}))


@when("the seller opens the analysis page once the report counts it")
def opens_the_page(world: World, stk):
    deadline = time.monotonic() + REPORT_WAIT_S
    report = _report(stk)
    while (report.get("unitCount"), report.get("outOfStockCount")) != (2, 1):
        assert time.monotonic() < deadline, report
        time.sleep(1)
        report = _report(stk)
    world.context.add_cookies(session_cookies(world.settings, stk.actors["seller"].token))
    world.page.goto(app_url(world.settings, "/seller/analytics"))
    wait_streamed(world.page, timeout=timeouts.NAVIGATION)


@then(
    "the stock card lists the first listing before the other, with stock 0 and a time since it is sold out"
)
def card_lists_it_first(world: World, stk):
    page: SellerAnalyticsPage = world.get_page(PageName.SELLER_ANALYTICS)  # type: ignore[assignment]
    rows = page.stock_table.get_by_role("row").filter(has=world.page.get_by_role("cell"))
    expect(rows).to_have_count(2, timeout=timeouts.NAVIGATION)
    for row, name, stock in ((rows.nth(0), "first", "0"), (rows.nth(1), "other", "9")):
        listing = ok(post(stk, None, o.LISTING, "GetListing", {"id": stk.listings[name]["id"]}))
        cells = row.get_by_role("cell")
        expect(cells.nth(0)).to_have_text(listing["listing"]["title"], use_inner_text=True)
        expect(cells.nth(2)).to_have_text(stock, use_inner_text=True)
    expect(rows.nth(0).get_by_role("cell").nth(3)).to_contain_text("/")
    expect(rows.nth(1).get_by_role("cell").nth(3)).to_have_text("–", use_inner_text=True)
