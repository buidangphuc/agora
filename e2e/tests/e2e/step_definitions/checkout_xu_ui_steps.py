from __future__ import annotations

import re
import time
import uuid

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.pages import CheckoutPage, OrderDetailPage
from tests.e2e.step_definitions.checkout_coherence_ui_steps import open_confirm
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401
from tests.e2e.support import checkout_coherence_support as cc
from tests.e2e.support import d2_support as d2
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import xu_support as xu
from tests.e2e.support.world import World

ORDER_URL = re.compile(r".*/account/orders/([0-9a-f-]{36})")
WAIT_S = 30.0


def _buyer(world: World) -> s.Actor:
    return cc.ctx(world)["xu_buyer"]


def _checkout(world: World) -> CheckoutPage:
    return world.get_page(PageName.CHECKOUT)  # type: ignore[return-value]


def _detail(world: World) -> OrderDetailPage:
    return OrderDetailPage(world.page)


def _wait_xu(oic, buyer: s.Actor, want: int) -> None:  # noqa: F811
    deadline = time.monotonic() + WAIT_S
    got = xu.number(xu.my_xu(oic, buyer), "balanceXu")
    while got != want and time.monotonic() < deadline:
        time.sleep(0.5)
        got = xu.number(xu.my_xu(oic, buyer), "balanceXu")
    assert got == want, f"the buyer has {got} xu, want {want}"


@given(
    parsers.parse(
        "a signed-in buyer with {amount:d} xu, a first purchase and an item of {price:d} dong in the cart"
    )
)
def given_buyer(world: World, oic, amount: int, price: int) -> None:  # noqa: F811
    shops = cc.seed_cart(world, "Đà Nẵng", [price])
    token = cc.buyer_token(world)
    buyer = s.Actor("cc-buyer", token, "buyer", s._sub(token))
    cc.ctx(world)["xu_buyer"] = buyer
    xu.first_purchase(oic, buyer)
    d2.add_to_cart(world, shops[0])
    xu.publish_reward(uuid.uuid4().hex, buyer.user_id, amount)
    _wait_xu(oic, buyer, amount)


@when('the buyer opens the payment step and turns on "Dùng xu"')
def when_switch(world: World) -> None:
    open_confirm(world)
    page = _checkout(world)
    page.continue_to("payment")
    expect(page.payment_radios.first).to_be_visible(timeout=timeouts.DEFAULT)
    page.xu_switch.check()
    world.page.wait_for_url(re.compile(r".*[?&]xu=1"), timeout=timeouts.NAVIGATION)


@then("the checkout asks for no payment method and the total is 0")
def then_free(world: World) -> None:
    page = _checkout(world)
    expect(page.nothing_to_pay.first).to_be_visible(timeout=timeouts.DEFAULT)
    expect(page.payment_radios).to_have_count(0)
    expect(page.order_total.first).to_have_text(re.compile(r"^\D*0\D*$"))


@when("the buyer places the xu order")
def when_place(world: World) -> None:
    page = _checkout(world)
    page.continue_to("confirm")
    expect(page.place_order_button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.place_order_button.click()
    world.page.wait_for_url(ORDER_URL, timeout=timeouts.NAVIGATION, wait_until="commit")


@then("the browser lands on that order, which becomes paid without a payment page")
def then_paid(world: World, oic) -> None:  # noqa: F811
    found = ORDER_URL.match(world.page.url)
    assert found, world.page.url
    cc.ctx(world)["xu_order"] = found.group(1)
    s.wait_status(oic, _buyer(world), found.group(1), s.PAID)


@when("the buyer cancels the xu order in the browser")
def when_cancel(world: World) -> None:
    world.page.reload()
    detail = _detail(world)
    detail.cancel_button.click()
    detail.cancel_confirm_button.click()
    expect(detail.cancelled_alert).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse("the buyer has {amount:d} xu again"))
def then_xu(world: World, oic, amount: int) -> None:  # noqa: F811
    _wait_xu(oic, _buyer(world), amount)
