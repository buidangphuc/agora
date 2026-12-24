"""Steps for port-order-inventory-correctness, order service scenarios.

Spec: order-checkout-correctness (minus the storefront requirement). Everything is driven
through the gateway with real, distinct users; the assertions read back the state the spec
promises (order status, listing stock, cart, buyer orders).
"""

from __future__ import annotations

import uuid

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import oic_order_support as s

_STATUS = {
    "Pending": s.PENDING,
    "Paid": s.PAID,
    "Shipped": s.SHIPPED,
    "Completed": s.COMPLETED,
    "Cancelled": s.CANCELLED,
}


@pytest.fixture
def oic():
    return s.OicWorld()


def _actor(w: s.OicWorld, name: str) -> s.Actor:
    return w.actors[name]


def _last(w: s.OicWorld):
    return w.responses["last"]


# ── actors and catalogue ─────────────────────────────────────────────────
@given(parsers.parse('a seller "{name}" who owns a listing "{listing}" with stock {stock:d}'))
def given_seller_listing(oic, name, listing, stock):
    seller = oic.actors.get(name) or s.register(oic, name, "seller")
    s.create_listing(oic, listing, seller, stock)


@given(parsers.parse('a buyer "{name}"'))
def given_buyer(oic, name):
    buyer = s.register(oic, name, "buyer")
    s.ensure_address(oic, buyer)


@given(parsers.parse('"{buyer}" has {qty:d} of "{listing}" in the cart'))
def given_cart(oic, buyer, qty, listing):
    s.add_to_cart(oic, _actor(oic, buyer), listing, qty)


@given(
    parsers.parse('"{buyer}" has a {status} order for {qty:d} of "{listing}"'),
    target_fixture="order_id",
)
def given_order(oic, buyer, status, qty, listing):
    b = _actor(oic, buyer)
    seller = oic.listings[listing]["seller"]
    order_id = s.place_order(oic, b, listing, qty)
    s.put_in_status(oic, order_id, b, seller, _STATUS[status])
    oic.orders["order"] = order_id
    return order_id


@given(parsers.parse("a platform voucher with a quota of {quota:d}"))
def given_voucher(oic, quota):
    admin = s.login_admin(oic)
    code = f"OIC{uuid.uuid4().hex[:8].upper()}"
    resp = s.post(
        oic,
        admin,
        s.PROMO,
        "CreateVoucher",
        {
            "code": code,
            "scope": "VOUCHER_SCOPE_PLATFORM",
            "discountType": "DISCOUNT_TYPE_PERCENT",
            "discountValue": "10",
            "minSpend": "0",
            "maxDiscount": "50000",
            "quota": str(quota),
            "startsAt": "2026-01-01T00:00:00Z",
            "endsAt": "2027-12-31T23:59:59Z",
        },
    )
    assert (s.ok(resp).get("voucher") or {}).get("code") == code, resp.text
    oic.data["voucher"] = code


@given(
    parsers.parse(
        '"{buyer}" has a Pending order for {qty:d} of "{listing}" placed with the voucher'
    ),
    target_fixture="order_id",
)
def given_voucher_order(oic, buyer, qty, listing):
    order_id = s.place_order(oic, _actor(oic, buyer), listing, qty, voucher=oic.data["voucher"])
    oic.orders["order"] = order_id
    return order_id


# ── checkout ─────────────────────────────────────────────────────────────
@when(parsers.parse('"{buyer}" checks out'))
def when_checkout(oic, buyer):
    oic.responses["last"] = s.checkout(oic, _actor(oic, buyer))


@then(parsers.parse('the call fails with "{code}"'))
def then_fails_with(oic, code):
    resp = _last(oic)
    assert (
        s.code_of(resp) == code
    ), f"expected {code}, got HTTP {resp.status_code}: {resp.text[:300]}"


@then("the call fails")
def then_fails(oic):
    resp = _last(oic)
    assert resp.status_code >= 400, f"call unexpectedly succeeded: {resp.text[:300]}"


@then("the call succeeds")
def then_succeeds(oic):
    resp = _last(oic)
    assert resp.status_code == 200, f"HTTP {resp.status_code}: {resp.text[:300]}"


@then(parsers.parse('"{buyer}" has {count:d} orders'))
def then_order_count(oic, buyer, count):
    got = s.buyer_orders(oic, _actor(oic, buyer))
    assert len(got) == count, f"{buyer} has {len(got)} orders, expected {count}: {got}"


@then(parsers.parse('the stock of "{listing}" is {stock:d}'))
def then_stock(oic, listing, stock):
    s.wait_stock(oic, listing, stock, timeout=15, stay=3)


@then(parsers.parse('the stock of "{listing}" is back to {stock:d}'))
def then_stock_back(oic, listing, stock):
    s.wait_stock(oic, listing, stock, timeout=30, stay=5)


@then(parsers.parse('the cart of "{buyer}" still holds {n:d} items'))
def then_cart_holds(oic, buyer, n):
    items = s.cart_items(oic, _actor(oic, buyer))
    assert len(items) == n, f"cart holds {len(items)} items, expected {n}: {items}"


# ── lifecycle ────────────────────────────────────────────────────────────
@when(parsers.parse('"{actor}" calls UpdateOrderStatus to {status} on the order'))
def when_update_status(oic, actor, status):
    oic.responses["last"] = s.post(
        oic,
        _actor(oic, actor),
        s.ORDER,
        "UpdateOrderStatus",
        {"id": oic.orders["order"], "status": _STATUS[status]},
    )


@then(parsers.parse('the order read by "{actor}" is {status}'))
def then_order_is(oic, actor, status):
    s.wait_status(oic, _actor(oic, actor), oic.orders["order"], _STATUS[status])


# ── saga view / force-fail ───────────────────────────────────────────────


@when(
    # re, not parse: parse's {field} never matches the empty fail_step ""
    parsers.re(r'the admin calls ForceFailSaga with fail_step "(?P<fail_step>[^"]*)" on the order'),
    target_fixture="force_fail",
)
def when_force_fail(oic, fail_step):
    # ForceFailSaga is admin-only (port-edge-authz-residuals / order-read-access)
    resp = s.post(
        oic,
        oic.actors.get("admin") or s.login_admin(oic),
        s.ORDER,
        "ForceFailSaga",
        {"orderId": oic.orders["order"], "failStep": fail_step},
    )
    oic.responses["last"] = resp
    return resp.json() if resp.status_code == 200 else {}
