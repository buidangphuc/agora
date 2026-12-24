from __future__ import annotations

import re
import time
from collections.abc import Callable
from typing import Any
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import AddressService, CartService, OrderService
from src.api.services.base_service import BaseService
from src.constants import PageName, timeouts
from src.models import User
from src.pages.checkout_page import CheckoutPage
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.support import d2_support as d2
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
VOUCHER_RPC = "/platform.promotion.v1.VoucherService/ListMyVouchers"
ISSUE_WAIT_S = 45


def _x(world: World) -> dict[str, Any]:
    return world.state.extra


def _until(fn: Callable[[], Any], *, timeout_s: float, what: str, interval_s: float = 1.0) -> Any:
    deadline = time.monotonic() + timeout_s
    last: Any = None
    while time.monotonic() < deadline:
        last = fn()
        if last:
            return last
        time.sleep(interval_s)
    raise AssertionError(f"timed out after {timeout_s:.0f}s waiting for {what} (last={last!r})")


def _my_vouchers(token: str) -> list[dict[str, Any]]:
    api = BaseService(token=token)
    try:
        return api.post(VOUCHER_RPC, {}).get("vouchers", [])
    finally:
        api.close()


def _new_user_voucher(token: str) -> dict[str, Any] | None:
    for voucher in _my_vouchers(token):
        if "NEW_USER" in str(voucher.get("kind", "")):
            return voucher
    return None


def _wait_voucher(token: str) -> dict[str, Any]:
    return _until(
        lambda: _new_user_voucher(token),
        timeout_s=ISSUE_WAIT_S,
        what="the NEW_USER voucher to be issued",
    )


def _register_buyer() -> dict[str, Any]:
    username, token = d2.register("buyer", "wc_buyer")
    return {
        "username": username,
        "token": token,
        "id": d2.principal_id(token),
    }


def _sign_in(world: World, buyer: dict[str, Any]) -> None:
    world.context.clear_cookies()
    world.context.add_cookies(
        [
            *session_cookies(world.settings, buyer["token"]),
            {
                "name": "agora_consent",
                "value": f"v=1&a=1&m=0&p=0&ts={int(time.time())}",
                "url": world.settings.base_url,
            },
        ]
    )
    world.service_factory.set_token(buyer["token"])
    world.state.current_user = User(
        username=buyer["username"],
        password=SETTINGS.seed_password,
        role="buyer",
        token=buyer["token"],
    )
    _x(world)["d2_buyer"] = world.state.current_user


def _buyer(world: World) -> dict[str, Any]:
    return _x(world)["wc_buyer"]


def _address(token: str) -> None:
    AddressService(token=token).create_address(
        recipient_name="Nguyen Van A",
        phone="0912345678",
        street="29 Lieu Giai",
        city="Hà Nội",
        ward="Phuong Lieu Giai",
        district="Quan Ba Dinh",
        is_default=True,
    )


def _checkout(world: World) -> CheckoutPage:
    return world.get_page(PageName.CHECKOUT)  # type: ignore[return-value]


def _seed_cart(world: World, buyer: dict[str, Any], price: int, quantity: int = 1) -> None:
    shop = d2.seed_shop(price=price)
    CartService(token=buyer["token"]).add_to_cart(shop["listing_id"], quantity)


# ── givens ────────────────────────────────────────────────────────────────────
@given("a welcome buyer holding a NEW_USER voucher is signed in")
def welcome_buyer_with_voucher(world: World) -> None:
    buyer = _register_buyer()
    buyer["voucher"] = _wait_voucher(buyer["token"])
    _x(world)["wc_buyer"] = buyer
    _sign_in(world, buyer)


@given(
    "a welcome buyer holding a NEW_USER voucher is signed in with a qualifying cart and an address"
)
def welcome_buyer_qualifying_cart(world: World) -> None:
    welcome_buyer_with_voucher(world)
    buyer = _buyer(world)
    _address(buyer["token"])
    min_spend = int(buyer["voucher"].get("minSpend") or 0)
    _seed_cart(world, buyer, max(min_spend, 100_000))


# ── whens ─────────────────────────────────────────────────────────────────────
@when("the welcome buyer opens the payment step")
def open_payment(world: World) -> None:
    world.navigate_to(PageName.CHECKOUT)
    page = _checkout(world)
    expect(page.stepper).to_be_visible(timeout=timeouts.NAVIGATION)
    page.continue_to("payment")


@when("the welcome buyer picks the voucher from the picker")
def pick_voucher(world: World) -> None:
    code = _buyer(world)["voucher"]["code"]
    checkout = _checkout(world)
    offer = checkout.platform_voucher.get_by_role("button", name=code, exact=True)
    expect(offer).to_be_enabled(timeout=timeouts.NAVIGATION)
    checkout.wait_until_interactive(offer)
    offer.click()


@when("the welcome buyer places an order")
def place_order(world: World) -> None:
    d2.place_order(world, d2.seed_shop())
    orders = OrderService(token=_buyer(world)["token"])
    _until(
        lambda: orders.list_buyer_orders().get("orders"),
        timeout_s=20,
        what="the order to be listed",
        interval_s=0.5,
    )


# ── thens ─────────────────────────────────────────────────────────────────────
@then("the voucher code is marked applied in the platform slot")
def code_applied(world: World) -> None:
    code = _buyer(world)["voucher"]["code"]
    slot = _checkout(world).platform_voucher
    expect(slot.get_by_role("button", name=f"Bỏ mã {code}")).to_be_visible(timeout=timeouts.DEFAULT)


@then("the checkout quote carries the voucher code as the platform voucher")
def quote_carries_code(world: World) -> None:
    code = _buyer(world)["voucher"]["code"]
    world.page.wait_for_url(
        lambda url: parse_qs(urlsplit(url).query).get("pv") == [code], timeout=timeouts.DEFAULT
    )


@then("the discount row shows a discount")
def discount_row(world: World) -> None:
    expect(_checkout(world).voucher_discount).to_contain_text(
        re.compile(r"\d"), timeout=timeouts.DEFAULT
    )
