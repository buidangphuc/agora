"""Steps of order/multishop_checkout.feature (change order-multishop-checkout).

Black box through the gateway: PreviewCheckout, CreateOrder, GetOrder, CancelOrder, payments and
VoucherService. Every actor is a separate registered user.
"""

from __future__ import annotations

from typing import Any

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import multishop_support as ms
from tests.e2e.support import oic_order_support as s


@pytest.fixture
def msw():
    return s.OicWorld()


def _d(w: s.OicWorld) -> dict[str, Any]:
    return w.data.setdefault("ms", {"req": {}, "preview": {}, "placed": {}, "vouchers": {}})


def _req(w: s.OicWorld, label: str) -> dict[str, Any]:
    return _d(w)["req"].setdefault(label, {"shop_vouchers": [], "platform": "", "item_ids": None})


def _shop_id(w: s.OicWorld, shop: str) -> str:
    return w.actors[f"shop-{shop}"].user_id


def _admin(w: s.OicWorld) -> s.Actor:
    return w.actors.get("admin") or s.login_admin(w)


def _placed(w: s.OicWorld, label: str) -> list[dict[str, Any]]:
    return _d(w)["placed"][label]


@given(parsers.parse('a shop "{shop}" selling a listing priced {price:d}'))
def shop_listing(msw: s.OicWorld, shop: str, price: int) -> None:
    seller = s.register(msw, "shop", "seller")
    msw.actors[f"shop-{shop}"] = seller
    s.create_listing(msw, f"shop-{shop}", seller, 50, price=price)


@given(parsers.parse('a buyer "{label}" in "{city}" with 1 of each shop\'s listing in the cart'))
def buyer_with_cart(msw: s.OicWorld, label: str, city: str) -> None:
    buyer = s.register(msw, label, "buyer")
    msw.actors[label] = buyer
    ms.create_address(msw, buyer, city)
    s.post(msw, buyer, s.CART, "ClearCart", {})
    for name in [k for k in msw.listings if k.startswith("shop-")]:
        s.add_to_cart(msw, buyer, name, 1)
    assert len(s.cart_items(msw, buyer)) == len([k for k in msw.listings if k.startswith("shop-")])


@given(parsers.parse('a shop voucher "{name}" of shop "{shop}" worth {amount:d} off'))
def shop_voucher_fixed(msw: s.OicWorld, name: str, shop: str, amount: int) -> None:
    code = ms.fresh_code("MSV")
    _d(msw)["vouchers"][name] = ms.seed_voucher(
        msw, msw.actors[f"shop-{shop}"], "VOUCHER_SCOPE_SHOP", code, fixed=amount
    )


@given(parsers.parse('a platform voucher "{name}" worth {amount:d} off with a quota of {quota:d}'))
def platform_voucher(msw: s.OicWorld, name: str, amount: int, quota: int) -> None:
    code = ms.fresh_code("MSP")
    _d(msw)["vouchers"][name] = ms.seed_voucher(
        msw, _admin(msw), "VOUCHER_SCOPE_PLATFORM", code, fixed=amount, quota=quota
    )


@given(parsers.parse('"{label}" applies shop voucher "{name}" to shop "{shop}"'))
@when(parsers.parse('"{label}" applies shop voucher "{name}" to shop "{shop}"'))
def apply_shop_voucher(msw: s.OicWorld, label: str, name: str, shop: str) -> None:
    _req(msw, label)["shop_vouchers"].append((_shop_id(msw, shop), _d(msw)["vouchers"][name]))


@given(parsers.parse('"{label}" applies platform voucher "{name}"'))
@when(parsers.parse('"{label}" applies platform voucher "{name}"'))
def apply_platform_voucher(msw: s.OicWorld, label: str, name: str) -> None:
    _req(msw, label)["platform"] = _d(msw)["vouchers"][name]


@when(parsers.parse('"{label}" places the order with the same selection'))
def place(msw: s.OicWorld, label: str) -> None:
    resp = ms.place(msw, msw.actors[label], _req(msw, label))
    orders = s.ok(resp).get("orders", [])
    assert orders, f"CreateOrder returned no orders: {resp.text[:300]}"
    _d(msw)["placed"][label] = orders


@given(parsers.parse('"{label}" pays online'))
def pays_online(msw: s.OicWorld, label: str) -> None:
    _req(msw, label)["method"] = s.ONLINE


@when(parsers.parse('"{label}" pays every placed order'))
def pay_all(msw: s.OicWorld, label: str) -> None:
    buyer = msw.actors[label]
    for order in _placed(msw, label):
        s.pay_order(msw, buyer, order["id"])
        s.wait_status(msw, buyer, order["id"], s.PAID)


@when(parsers.parse('"{label}" cancels the second placed order'))
def cancel_second(msw: s.OicWorld, label: str) -> None:
    order = _placed(msw, label)[1]
    s.ok(s.post(msw, msw.actors[label], s.ORDER, "CancelOrder", {"id": order["id"]}))


@then(parsers.parse('"{label}" can place the same selection'))
def can_place(msw: s.OicWorld, label: str) -> None:
    place(msw, label)


@when(parsers.parse('"{label}" cancels the first placed order'))
def cancel_first(msw: s.OicWorld, label: str) -> None:
    order = _placed(msw, label)[0]
    s.ok(s.post(msw, msw.actors[label], s.ORDER, "CancelOrder", {"id": order["id"]}))


@then("the first placed order is cancelled")
def first_cancelled(msw: s.OicWorld) -> None:
    order = _placed(msw, "b1")[0]
    assert s.order_status(msw, msw.actors["b1"], order["id"]) == s.CANCELLED


@then(parsers.parse('"{label}" is refused the same selection because the voucher is used up'))
def voucher_still_held(msw: s.OicWorld, label: str) -> None:
    resp = ms.place(msw, msw.actors[label], _req(msw, label))
    assert s.code_of(resp) == "failed_precondition", f"{resp.status_code}: {resp.text[:300]}"
    assert "quota_exhausted" in resp.text, resp.text


@then(
    parsers.parse(
        "the second placed order keeps total amount {total:d} and platform discount {amount:d}"
    )
)
def sibling_unchanged(msw: s.OicWorld, total: int, amount: int) -> None:
    order = _placed(msw, "b1")[1]
    got = s.get_order(msw, msw.actors["b1"], order["id"])
    assert ms.n(got.get("totalAmount")) == total, got
    assert ms.n(got.get("platformDiscountAmount")) == amount, got
