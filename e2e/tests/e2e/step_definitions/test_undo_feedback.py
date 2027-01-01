# ruff: noqa: F811
"""Binds order/undo_feedback.feature (feedback-in-apps)."""

from __future__ import annotations

import re
import time

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, scenarios, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import SellerOrderReturnsPage
from tests.e2e.step_definitions.prm_rma_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.prm_rma_steps import prm  # noqa: F401  (fixture)
from tests.e2e.step_definitions.prm_rma_ui_steps import _sign_in
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import order_work_support as feed
from tests.e2e.support import parcel_support
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.world import World

scenarios("order/undo_feedback.feature")

APPROVED = "Đã duyệt"
ARRIVED = "Tiền đã về"
DONE = "Đã xong"
ARRIVAL_S = 90.0
EXPECTED_AMOUNT = re.compile(r"(\S+) \(dự kiến\)")
LAST_DAY = re.compile(r"khiếu nại trước (.+?)\.")


def _delivered(prm, b: str, methods: tuple[str, ...], qty: int = 1) -> list[str]:
    seller, buyer = prm.actors["seller"], p.buyer(prm, b)
    orders = []
    for method in methods:
        if method == r.o.COD:
            order_id = ol.place(prm, buyer, "L", qty, method)
        else:
            order_id, _ = p.place_and_pay(prm, buyer, "L", qty)
        ol.ship(prm, order_id, seller)
        orders.append(order_id)
    parcel_support.deliver(*[(order_id, buyer.token) for order_id in orders])
    return orders


def _open(world: World, prm, who: str, order_id: str) -> Locator:
    settings = world.settings
    seller = who == "seller"
    _sign_in(world, prm.actors["seller" if seller else "b1"])
    base = settings.seller_base_url if seller else settings.base_url
    path = f"/seller/orders/{order_id}" if seller else f"/account/orders/{order_id}"
    goto_streamed(world.page, f"{base.rstrip('/')}{path}?tab=returns")
    card = world.page.get_by_test_id("seller-return" if seller else "undo-card")
    card = card.filter(visible=True)
    expect(card).to_have_count(1, timeout=timeouts.NAVIGATION)
    return card


def _wait_badge(world: World, card: Locator, text: str) -> None:
    badge = card.get_by_test_id("undo-badge")
    deadline = time.monotonic() + ARRIVAL_S
    while badge.inner_text() != text and time.monotonic() < deadline:
        time.sleep(2)
        world.page.reload(wait_until="domcontentloaded")
        badge.wait_for(timeout=timeouts.NAVIGATION)
    expect(badge).to_have_text(text)


@given(
    parsers.parse('"{b}" has two delivered orders of one listing, one paid online and one in cash')
)
def two_delivered(prm, b):
    seller = r.o.register(prm, "seller", "seller")
    r.o.create_listing(prm, "L", seller, 200, price=100_000)
    prm.data["online"], prm.data["cash"] = _delivered(prm, b, (r.o.ONLINE, r.o.COD), 5)


@when(parsers.parse('"{b}" asks to return 1 unit of each'))
def asks_for_both(prm, b):
    for kind in ("online", "cash"):
        ret = r.ok(r.request_units(prm, prm.actors[b], prm.data[kind], 1))["returnRequest"]
        prm.data["returns"][kind] = ret["id"]


@when("the seller approves both returns")
def approves_both(prm):
    for kind in ("online", "cash"):
        r.approve(prm, prm.actors["seller"], prm.data["returns"][kind])


@then("the buyer and the seller read both returns as approved with the same amounts")
def both_approved(world: World, prm):
    amounts = set()
    for who in ("buyer", "seller"):
        for kind in ("online", "cash"):
            card = _open(world, prm, who, prm.data[kind])
            expect(card).to_contain_text("Trả hàng")
            expect(card.get_by_test_id("undo-badge")).to_have_text(APPROVED)
            found = EXPECTED_AMOUNT.search(card.inner_text())
            assert found, card.inner_text()
            amounts.add(found.group(1))
    assert len(amounts) == 1, amounts


@when(parsers.parse('the seller refunds both, pays the cash and "{b}" confirms it'))
def refunds_both(prm, b):
    seller = prm.actors["seller"]
    for kind in ("online", "cash"):
        r.ok(r.decide_return(prm, seller, prm.data["returns"][kind], r.REFUND_NOW))
    r.ok(r.report_cash_paid(prm, seller, prm.data["returns"]["cash"]))
    r.ok(r.confirm_cash_received(prm, prm.actors[b], prm.data["returns"]["cash"]))


@then("the buyer and the seller read the online return as arrived and the cash return as done")
def both_ended(world: World, prm):
    for who in ("buyer", "seller"):
        for kind, badge in (("online", ARRIVED), ("cash", DONE)):
            _wait_badge(world, _open(world, prm, who, prm.data[kind]), badge)


@given(parsers.parse('"{b}" has asked to return a part of a delivered order'))
def asked_for_a_part(prm, b):
    p.seller_with_listing(prm, 500_000, "L")
    (prm.orders["order"],) = _delivered(prm, b, (r.o.ONLINE,))
    ret = r.new_return(prm, prm.actors[b], prm.orders["order"], 100_000)
    prm.data["returns"]["R1"] = ret["id"]


@when(parsers.parse('the seller rejects the return with "{reason}"'))
def rejects(world: World, prm, reason):
    prm.data["reason"] = reason
    card = _open(world, prm, "seller", prm.orders["order"])
    page = SellerOrderReturnsPage(world.page)
    page.reject(prm.data["returns"]["R1"], reason)
    expect(card.get_by_test_id("undo-sentence")).to_contain_text(
        reason, timeout=timeouts.NAVIGATION
    )


@when(parsers.parse('"{b}" follows the notice of the rejection in the inbox'))
def follows_the_notice(world: World, prm, b):
    buyer, order_id = prm.actors[b], prm.orders["order"]
    want = {"code": feed.RETURN_REJECTED_BUYER, "order_id": order_id}
    assert feed.wait_count(prm, buyer, **want), feed.feed(prm, buyer)
    _sign_in(world, buyer)
    goto_streamed(world.page, f"{world.settings.base_url.rstrip('/')}/notifications")
    notice = (
        world.page.get_by_test_id("notification-item")
        .filter(has_text=f"#{order_id[:8]}")
        .filter(has_text="Yêu cầu của bạn bị từ chối")
        .filter(visible=True)
    )
    expect(notice).to_have_count(1, timeout=timeouts.NAVIGATION)
    prm.data["notice"] = notice.inner_text()
    SellerOrderReturnsPage(world.page).wait_until_interactive(notice)
    notice.click()
    world.page.wait_for_url(f"**/account/orders/{order_id}?tab=returns")


@then("the notice and the page it opens name the reason and the same last day to complain")
def same_reason_and_day(world: World, prm):
    reason, notice = prm.data["reason"], prm.data["notice"]
    found = LAST_DAY.search(notice)
    assert reason in notice and found, notice
    sentence = world.page.get_by_test_id("undo-sentence").filter(visible=True)
    expect(sentence).to_contain_text(reason, timeout=timeouts.NAVIGATION)
    expect(sentence).to_contain_text(found.group(1))


@then(parsers.parse('the page offers "{label}"'))
def page_offers(world: World, label):
    button = world.page.get_by_test_id("undo-action-dispute").filter(visible=True)
    expect(button).to_have_text(label)
