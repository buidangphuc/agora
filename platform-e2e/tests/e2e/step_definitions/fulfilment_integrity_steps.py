"""Steps for order/fulfilment_integrity.feature (order-fulfilment-integrity, promotion-quota-integrity)."""

from __future__ import annotations

import time
import uuid

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import given_voucher_order
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol

_SETTLE_S = 25.0

when(
    parsers.parse(
        '"{buyer}" has a Pending order for {qty:d} of "{listing}" placed with the voucher'
    ),
    target_fixture="order_id",
)(given_voucher_order)


def _ship(oic, seller: str, code: str):
    return s.post(
        oic,
        oic.actors[seller],
        s.ORDER,
        "CreateShipment",
        {"orderId": oic.orders["order"], "carrier": "SPX Express", "trackingCode": code},
    )


def _used(oic) -> int:
    admin = oic.actors["admin"]
    voucher = s.ok(s.post(oic, admin, s.PROMO, "GetVoucher", {"code": oic.data["voucher"]}))
    return int((voucher.get("voucher") or {}).get("used") or 0)


def _try_voucher(oic, buyer: str, qty: int, listing: str):
    b = oic.actors[buyer]
    s.post(oic, b, s.CART, "ClearCart", {})
    s.ensure_address(oic, b)
    s.add_to_cart(oic, b, listing, qty)
    return s.checkout(oic, b, voucher=oic.data["voucher"])


@given(parsers.parse('"{seller}" ships the order with a remembered tracking code'))
def ship_remembered(oic, seller):
    oic.data["dup_code"] = f"DUP{uuid.uuid4().hex[:10]}"
    s.ok(_ship(oic, seller, oic.data["dup_code"]))


@when(parsers.parse('"{seller}" calls CreateShipment for the order with the remembered tracking code'))
def ship_duplicate(oic, seller):
    oic.responses["last"] = _ship(oic, seller, oic.data["dup_code"])


@given(parsers.parse('"{buyer}" has an unpaid online order for {qty:d} of "{listing}"'))
def unpaid_online_order(oic, buyer, qty, listing):
    oic.orders["order"] = ol.place(
        oic, oic.actors[buyer], listing, qty, "PAYMENT_METHOD_MOCK_BANK"
    )


@when(parsers.parse('"{buyer}" confirms receipt of the order'))
def confirm_receipt(oic, buyer):
    s.ok(s.post(oic, oic.actors[buyer], s.ORDER, "ConfirmReceipt", {"id": oic.orders["order"]}))


@then(parsers.parse('the shipment of the order is not readable by "{buyer}"'))
def no_shipment_for(oic, buyer):
    resp = s.post(
        oic, oic.actors[buyer], s.ORDER, "GetShipmentTracking", {"orderId": oic.orders["order"]}
    )
    assert s.code_of(resp) == "not_found", f"HTTP {resp.status_code}: {resp.text[:300]}"


@given(parsers.parse("the voucher is used {n:d} times"))
@then(parsers.parse("the voucher is used {n:d} times"))
def voucher_used(oic, n):
    assert _used(oic) == n


@then(parsers.parse("the voucher ends up used {n:d} times"))
def voucher_ends_used(oic, n):
    deadline = time.monotonic() + _SETTLE_S
    while (got := _used(oic)) != n and time.monotonic() < deadline:
        time.sleep(0.5)
    assert got == n, f"voucher used {got} times, expected {n}"


@then(parsers.parse('"{buyer}" cannot check out {qty:d} of "{listing}" with the voucher'))
def voucher_refused(oic, buyer, qty, listing):
    resp = _try_voucher(oic, buyer, qty, listing)
    assert s.code_of(resp) == "failed_precondition", f"HTTP {resp.status_code}: {resp.text[:300]}"
    assert "voucher" in resp.text.lower(), resp.text
    assert s.buyer_orders(oic, oic.actors[buyer]) == []


@then(parsers.parse('"{buyer}" can check out {qty:d} of "{listing}" with the voucher'))
def voucher_accepted(oic, buyer, qty, listing):
    s.ok(_try_voucher(oic, buyer, qty, listing))
