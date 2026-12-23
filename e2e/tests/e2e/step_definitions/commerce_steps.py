"""Commerce access control + saga steps (port-security-hardening).

Covers security/promotion_access.feature, payment/mock_payment_gate.feature and ops/boot_guard_payment.feature. Everything runs
black box through the gateway (Connect JSON) with real, distinct users; the boot-guard
scenario starts the real payment image with ``docker run --rm`` and never touches
the running stack.
"""

from __future__ import annotations

import base64
import json
import os
import subprocess
import time
import uuid

import httpx
from pytest_bdd import given, parsers, then, when

from src.api.services import (
    AddressService,
    AuthService,
    BaseService,
    CartService,
    ListingService,
    OrderService,
    PaymentService,
)
from src.models import Listing
from src.utils import get_test_data_manager
from tests.e2e.support import flash_hold_support as fh
from tests.e2e.support.world import World

PASSWORD = "Sup3r-secret-pass!"
_VOUCHER = "/platform.promotion.v1.VoucherService/"
_SUBSCRIPTION = "/platform.promotion.v1.SubscriptionService/"
_SPONSORED = "/platform.promotion.v1.SponsoredService/"
_PAID_STATES = ("ORDER_STATUS_PAID", "ORDER_STATUS_SHIPPED", "ORDER_STATUS_COMPLETED")
_SETTLE_TIMEOUT_S = 25.0


# ── helpers ──────────────────────────────────────────────────────────────
def _subject(token: str) -> str:
    """The JWT `sub` claim (the principal id). Unverified decode: ids only."""
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload))["sub"]


def _user(role: str) -> dict[str, str]:
    token = AuthService().register(f"e2e_{role}_{uuid.uuid4().hex[:10]}", PASSWORD, role=role)
    return {"token": token, "id": _subject(token)}


def _call(token: str | None, endpoint: str, body: dict) -> httpx.Response:
    svc = BaseService(token=token)
    try:
        return svc.send("POST", endpoint, json_body=body)
    finally:
        svc.close()


def _x(world: World) -> dict:
    return world.state.extra


def _save_address(token: str) -> None:
    AddressService(token=token).create_address(
        recipient_name="Nguyen Van A",
        phone="0912345678",
        street="29 Lieu Giai",
        city="Ha Noi",
        ward="Phuong Lieu Giai",
        district="Quan Ba Dinh",
        is_default=True,
    )


def _stock(world: World) -> int:
    seller = _x(world)["seller"]["token"]
    listing = ListingService(token=seller).get_listing(_x(world)["listing_id"])
    return int(listing.get("stock") or 0)


def _voucher_used(token: str, code: str) -> int:
    resp = _call(token, _VOUCHER + "GetVoucher", {"code": code})
    assert resp.status_code == 200, f"GetVoucher {code}: {resp.status_code} {resp.text}"
    return int((resp.json().get("voucher") or {}).get("used") or 0)


def _wait_paid(token: str, order_id: str) -> dict:
    """The order turns PAID when the order service consumes PaymentSettled from Kafka; poll."""
    orders = OrderService(token=token)
    order: dict = {}
    deadline = time.monotonic() + _SETTLE_TIMEOUT_S
    while time.monotonic() < deadline:
        order = orders.get_order(order_id).get("order", {})
        if order.get("status") in _PAID_STATES:
            break
        time.sleep(0.5)
    return order


# ── actors and seed data ─────────────────────────────────────────────────
@given("a commerce buyer")
@given("a commerce buyer with a saved address")
def commerce_buyer(world: World) -> None:
    buyer = _user("buyer")
    _save_address(buyer["token"])
    _x(world)["buyer"] = buyer


@given(
    parsers.parse(
        "a commerce seller with a published listing priced {price:d} with stock {stock:d}"
    )
)
def commerce_seller_with_listing(world: World, price: int, stock: int) -> None:
    seller = _user("seller")
    listing = Listing(
        title=f"[E2E][Commerce] {uuid.uuid4().hex[:8]}",
        category_id="cat-electronics",
        price=price,
        stock=stock,
        status="published",
        description="Sản phẩm seed tự động cho Commerce access E2E.",
    )
    ListingService(token=seller["token"]).create_listing(listing)
    assert listing.listing_id, "listing was not created"
    _x(world).update(seller=seller, listing_id=listing.listing_id, price=price, stock=stock)


@given(parsers.parse("an admin created a {percent:d} percent voucher with a quota of {quota:d}"))
def admin_creates_voucher(world: World, percent: int, quota: int) -> None:
    _create_voucher(world, percent, quota)


@given(
    parsers.parse(
        "an admin created a {percent:d} percent voucher with a quota of {quota:d}"
        " and a limit of {limit:d} per buyer"
    )
)
def admin_creates_limited_voucher(world: World, percent: int, quota: int, limit: int) -> None:
    _create_voucher(world, percent, quota, perUserLimit=limit)


def _create_voucher(world: World, percent: int, quota: int, **extra: int) -> None:
    admin = get_test_data_manager().get_user_by_role("admin")
    token = AuthService().login(admin.username, admin.password)
    code = f"E2EC{uuid.uuid4().hex[:8].upper()}"
    resp = _call(
        token,
        _VOUCHER + "CreateVoucher",
        {
            "code": code,
            "scope": "VOUCHER_SCOPE_PLATFORM",
            "discountType": "DISCOUNT_TYPE_PERCENT",
            "discountValue": percent,
            "quota": quota,
            "startsAt": "2026-01-01T00:00:00Z",
            "endsAt": "2030-01-01T00:00:00Z",
            **extra,
        },
    )
    assert resp.status_code == 200, f"CreateVoucher: {resp.status_code} {resp.text}"
    _x(world).update(voucher_code=code, voucher_percent=percent)
    assert _voucher_used(token, code) == 0, "fresh voucher already redeemed"


# ── voucher saga RPCs ────────────────────────────────────────────────────
def _preview(world: World, code: str, subtotal: int) -> httpx.Response:
    buyer = _x(world)["buyer"]
    _x(world)["preview_id"] = f"preview:{buyer['id']}:{code}"
    return _call(
        buyer["token"],
        _VOUCHER + "ValidateAndReserve",
        {
            "reservationId": _x(world)["preview_id"],
            "code": code,
            "buyerId": buyer["id"],
            "cartSubtotal": subtotal,
        },
    )


@when(
    parsers.parse(
        "the buyer previews the created voucher {times:d} times for a {subtotal:d} subtotal"
    )
)
def buyer_previews_created(world: World, times: int, subtotal: int) -> None:
    code = _x(world)["voucher_code"]
    _x(world)["previews"] = [_preview(world, code, subtotal) for _ in range(times)]


@then(parsers.parse("every preview is valid with a discount of {amount:d}"))
def every_preview_valid(world: World, amount: int) -> None:
    for resp in _x(world)["previews"]:
        assert resp.status_code == 200, f"{resp.status_code}: {resp.text}"
        body = resp.json()
        assert body.get("valid") is True, body
        assert int(body.get("discountAmount") or 0) == amount, body


@then("no voucher hold exists for the buyer's preview")
def no_preview_hold(world: World) -> None:
    rows = fh.psql(
        "SELECT count(*) FROM voucher_reservations "
        f"WHERE reservation_id = {fh.sql_lit(_x(world)['preview_id'])}"
    ).stdout.strip()
    assert rows == "0", f"{rows} hold rows for a preview"


# ── plans, ads, entitlements ─────────────────────────────────────────────
# ── checkout through the saga ────────────────────────────────────────────
def _checkout(world: World, quantity: int, voucher: bool) -> None:
    x = _x(world)
    token = x["buyer"]["token"]
    CartService(token=token).clear_cart()
    CartService(token=token).add_to_cart(listing_id=x["listing_id"], quantity=quantity)
    payload: dict = {"paymentMethod": "PAYMENT_METHOD_MOCK_BANK"}
    if voucher:
        payload["voucherCode"] = x["voucher_code"]
    created = OrderService(token=token).create_order(payload)
    order_id = created["orders"][0]["id"]
    x.update(order_id=order_id, quantity=quantity)
    x["payment"] = PaymentService(token=token).mock_pay(order_id)


@when(
    parsers.parse(
        "the buyer checks out {quantity:d} of the listing with the voucher"
        " and pays with the mock payment"
    )
)
def checkout_with_voucher(world: World, quantity: int) -> None:
    _checkout(world, quantity, voucher=True)


@when(
    parsers.parse("the buyer checks out {quantity:d} of the listing and pays with the mock payment")
)
def checkout_without_voucher(world: World, quantity: int) -> None:
    _checkout(world, quantity, voucher=False)


@then("the payment succeeds")
def payment_succeeds(world: World) -> None:
    tx = _x(world)["payment"].get("transaction") or {}
    assert tx.get("status") == "PAYMENT_STATUS_PAID", f"payment not settled: {_x(world)['payment']}"


@then("the order becomes paid")
def order_becomes_paid(world: World) -> None:
    x = _x(world)
    order = _wait_paid(x["buyer"]["token"], x["order_id"])
    assert order.get("status") in _PAID_STATES, f"order {x['order_id']} is {order.get('status')!r}"
    x["order"] = order


@then(parsers.parse("the order is paid with the {percent:d} percent voucher discount applied"))
def order_paid_with_discount(world: World, percent: int) -> None:
    x = _x(world)
    order = _wait_paid(x["buyer"]["token"], x["order_id"])
    assert order.get("status") in _PAID_STATES, f"order {x['order_id']} is {order.get('status')!r}"
    subtotal = x["price"] * x["quantity"]
    expected = subtotal - subtotal * percent // 100  # subtotal >= 500k ships free
    assert int(order["totalAmount"]) == expected, f"total {order['totalAmount']} != {expected}"
    assert expected < subtotal, "the voucher did not reduce the total"


@then("the voucher redemption is committed once")
def voucher_committed_once(world: World) -> None:
    x = _x(world)
    token = x["buyer"]["token"]
    order = _wait_paid(token, x["order_id"])
    assert order.get("status") in _PAID_STATES, f"order {x['order_id']} is {order.get('status')!r}"
    deadline = time.monotonic() + _SETTLE_TIMEOUT_S
    used = _voucher_used(token, x["voucher_code"])
    while used < 1 and time.monotonic() < deadline:
        time.sleep(0.5)
        used = _voucher_used(token, x["voucher_code"])
    assert used == 1, f"voucher {x['voucher_code']} redeemed {used} times, expected exactly 1"


# ── a seller buying their own listing ────────────────────────────────────


# ── boot guard (black-box docker run) ────────────────────────────────────
@when(parsers.parse('the payment image is started with ENV "{env}" and MOCK_DATA "{mock}"'))
def start_payment_image(world: World, env: str, mock: str) -> None:
    image = os.getenv("PAYMENT_BOOT_IMAGE", "agora-payment:local")
    cmd = [
        "docker", "run", "--rm",
        "-e", f"ENV={env}",
        "-e", "GRPC_PORT=50056",
        "-e", f"MOCK_DATA={mock}",
        image,
    ]  # fmt: skip
    proc = subprocess.run(cmd, capture_output=True, text=True, timeout=90, check=False)
    _x(world)["boot"] = proc
    world.logger.info(f"{image} exited {proc.returncode}: {proc.stderr.strip()[:300]}")


@then("the process exits non-zero")
def process_exits_nonzero(world: World) -> None:
    proc = _x(world)["boot"]
    assert proc.returncode not in (0, 125, 126, 127), (
        f"expected the service to exit by itself with a failure, got {proc.returncode}: "
        f"{proc.stderr[:300]}"
    )


@then("its log names MOCK_DATA")
def log_names_mock_payments(world: World) -> None:
    proc = _x(world)["boot"]
    assert (
        "MOCK_DATA" in proc.stdout + proc.stderr
    ), f"log does not name MOCK_DATA: {proc.stdout[-300:]} {proc.stderr[-300:]}"
