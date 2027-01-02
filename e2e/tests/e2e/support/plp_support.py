"""Gateway flows for port-payment-ledger-integrity (area plp-pay).

Everything goes through the public edge (Connect JSON). Actors are separate registered users
(one seller per scenario, distinct buyers), listings are priced so an order's payment amount is
the spec's figure (shipping is not part of the payment: the order total is price x quantity).
Ledger rows are read through the gateway (`ListLedgerEntries`, `GetWalletBalance`).
"""

from __future__ import annotations

import time
import uuid
from typing import Any

import httpx

from config.settings import get_settings
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import parcel_support
from tests.e2e.support.oic_order_support import Actor, OicWorld, code_of, ok, post

PAYMENT = o.PAYMENT
SETTLE_WAIT_S = 40.0  # two relayer polls (~1-3 s each) with a wide margin
QUIET_S = 3.0

SETTLEMENT = "ORDER_SETTLEMENT"
DEDUCTION = "REFUND_DEDUCTION"
PAID = "PAYMENT_STATUS_PAID"
PARTIALLY_REFUNDED = "PAYMENT_STATUS_PARTIALLY_REFUNDED"
SENTINEL_PRICE = 600_000  # >= the free-shipping subtotal: the payment equals the price
SHIPPING_FEE = 20_000
FREE_SHIPPING_FROM = 500_000


def price_for(amount: int) -> int:
    """Listing price whose one-item order pays exactly `amount` (the order service adds a 20000 shipping
    fee below a 500000 subtotal)."""
    return amount if amount >= FREE_SHIPPING_FROM else amount - SHIPPING_FEE


def seller_with_listing(w: OicWorld, amount: int, name: str = "L", stock: int = 200) -> Actor:
    """The scenario's seller (created on first use) and a published listing whose order pays `amount`."""
    seller = w.actors.get("seller") or o.register(w, "seller", "seller")
    o.create_listing(w, name, seller, stock, price=price_for(amount))
    w.listings[name]["amount"] = amount
    return seller


def buyer(w: OicWorld, name: str = "buyer") -> Actor:
    b = w.actors.get(name) or o.register(w, name, "buyer")
    o.ensure_address(w, b)
    return b


# ── payments ─────────────────────────────────────────────────────────────
def pay(w: OicWorld, b: Actor, order_id: str) -> str:
    """Open and settle the mock payment of one online order; returns the transaction id."""
    tx_id = o.open_payment(w, b, order_id)
    ok(o.settle_payment(w, b, tx_id))
    w.data.setdefault("tx", {})[order_id] = tx_id
    return tx_id


def place_and_pay(w: OicWorld, b: Actor, listing: str = "L", qty: int = 1) -> tuple[str, str]:
    """A fresh order of `listing`, paid and `Paid` at the order service: (order id, transaction id)."""
    order_id = o.place_order(w, b, listing, qty, method=o.ONLINE)
    tx_id = pay(w, b, order_id)
    o.wait_status(w, b, order_id, o.PAID)
    return order_id, tx_id


def payment_of(w: OicWorld, b: Actor, order_id: str) -> dict:
    return ok(post(w, b, PAYMENT, "GetPayment", {"orderId": order_id})).get("transaction", {})


def wait_payment_status(
    w: OicWorld, b: Actor, order_id: str, expected: str, timeout: float = SETTLE_WAIT_S
) -> dict:
    deadline = time.monotonic() + timeout
    tx: dict = {}
    while time.monotonic() < deadline:
        try:
            tx = payment_of(w, b, order_id)
        except (AssertionError, httpx.HTTPError):  # the payment service restarting
            tx = {}
        if tx.get("status") == expected:
            return tx
        time.sleep(0.5)
    raise AssertionError(f"payment of order {order_id} is {tx.get('status')!r}, want {expected!r}")


# ── ledger reads ─────────────────────────────────────────────────────────
def ledger(w: OicWorld, seller: Actor) -> list[dict]:
    resp = post(w, seller, PAYMENT, "ListLedgerEntries", {"page": {"pageSize": 200}})
    return ok(resp).get("entries", [])


def rows(w: OicWorld, seller: Actor, type_: str, amount: int | None = None) -> list[dict]:
    got = [e for e in ledger(w, seller) if e.get("entryType") == f"WALLET_TRANSACTION_TYPE_{type_}"]
    if amount is not None:
        got = [e for e in got if int(e.get("amount", 0)) == amount]
    return got


def balance(w: OicWorld, seller: Actor) -> int:
    return int(ok(post(w, seller, PAYMENT, "GetWalletBalance", {})).get("balance", 0))


def wait_rows(
    w: OicWorld,
    seller: Actor,
    type_: str,
    amount: int,
    count: int,
    timeout: float = SETTLE_WAIT_S,
) -> list[dict]:
    """Poll until the seller has `count` rows of `type_`/`amount`; returns them."""
    deadline = time.monotonic() + timeout
    got: list[dict] = []
    while time.monotonic() < deadline:
        try:
            got = rows(w, seller, type_, amount)
        except (AssertionError, httpx.HTTPError):  # the payment service restarting
            got = []
        if len(got) >= count:
            return got
        time.sleep(0.5)
    raise AssertionError(
        f"seller has {len(got)} {type_} row(s) of {amount} after {timeout:.0f}s, want {count}: "
        f"{ledger(w, seller)}"
    )


def wait_balance(w: OicWorld, seller: Actor, expected: int, timeout: float = SETTLE_WAIT_S) -> int:
    deadline = time.monotonic() + timeout
    got = balance(w, seller)
    while got != expected and time.monotonic() < deadline:
        time.sleep(0.5)
        got = balance(w, seller)
    assert got == expected, f"seller balance {got}, want {expected}: {ledger(w, seller)}"
    return got


def settle_sentinel(w: OicWorld, seller: Actor) -> None:
    """Pay a sentinel order of the same seller and wait for its credit.

    The settlement consumer reads one ordered partition, so once the sentinel is credited every
    earlier event of the scenario has been applied (or parked): absence checks that follow are
    not racing the consumer.
    """
    n = w.data["sentinels"] = w.data.get("sentinels", 0) + 1
    name = f"SENT{n}"
    price = SENTINEL_PRICE + n
    o.create_listing(w, name, seller, 20, price=price)
    b = buyer(w, "sentinel_buyer")
    order_id = o.place_order(w, b, name, 1, method=o.ONLINE)
    pay(w, b, order_id)
    o.wait_status(w, b, order_id, o.PAID)
    wait_rows(w, seller, SETTLEMENT, price, 1)
    w.data.setdefault("sentinel_amounts", []).append(price)


def quiet(w: OicWorld, check, seconds: float = QUIET_S) -> None:
    """`check()` holds now and still holds after `seconds` (a late consumer would break it)."""
    check()
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        time.sleep(0.5)
    check()


# ── refunds ──────────────────────────────────────────────────────────────
def new_refund_id(label: str = "") -> str:
    """A refund id that is unique across scenarios and runs (refund ids are global keys).

    1-64 characters of [A-Za-z0-9._:-], as CreateGoodwillRefund requires.
    """
    return f"e2e-{uuid.uuid4().hex[:20]}" + (f"-{label}" if label else "")


def refund(
    w: OicWorld,
    actor: Actor,
    order_id: str,
    goods: int,
    note: str = "e2e",
    refund_id: str | None = None,
    shipping: int = 0,
    borne_by: str | None = None,
) -> httpx.Response:
    """CreateGoodwillRefund through the gateway; `refund_id` is required by the API, so a fresh one
    is generated when the caller gives none. The id used is left in `w.data["last_refund_id"]`."""
    rid = refund_id or new_refund_id()
    w.data["last_refund_id"] = rid
    w.data.setdefault("refund_ids", []).append(rid)
    return post(
        w,
        actor,
        o.ORDER,
        "CreateGoodwillRefund",
        {
            "orderId": order_id,
            "refundId": rid,
            "goodsAmount": goods,
            "shippingAmount": shipping,
            "note": note,
            "reasonCode": "GOODWILL_REASON_LATE_DELIVERY",
            **({"borneBy": borne_by} if borne_by else {}),
        },
    )


def payout_history(w: OicWorld, seller: Actor) -> list[dict]:
    return ok(post(w, seller, PAYMENT, "ListPayoutHistory", {})).get("payouts", [])


def held(w: OicWorld, seller: Actor) -> int:
    return int(ok(post(w, seller, PAYMENT, "GetWalletBalance", {})).get("held", 0))


def require_return_wait(margin_s: float = 10.0) -> float:
    """The return window in seconds; fails at once when it is too long to wait out."""
    settings = get_settings()
    window = settings.return_window_s
    assert window + margin_s <= settings.max_wait_s, (
        f"RETURN_WINDOW is {window:.0f}s, longer than PLP_MAX_WAIT_S={settings.max_wait_s:.0f}s: "
        "money is released only after it, so this scenario needs an environment with a short window"
    )
    return window


def ship_and_complete(w: OicWorld, seller: Actor, buyer: Actor, order_id: str) -> None:
    ok(post(w, seller, o.ORDER, "UpdateOrderStatus", {"id": order_id, "status": o.SHIPPED}))
    parcel_support.receive((order_id, buyer.token))


def wait_released(w: OicWorld, seller: Actor, held_before: int, timeout: float) -> None:
    """Poll until the seller's held amount drops below `held_before`."""
    deadline = time.monotonic() + timeout
    got = held(w, seller)
    while got >= held_before and time.monotonic() < deadline:
        time.sleep(1)
        got = held(w, seller)
    assert (
        got < held_before
    ), f"held is {got} after {timeout:.0f}s, was {held_before}: {ledger(w, seller)}"


def credit_and_release(w: OicWorld, seller: Actor, b: Actor, listing: str, price: int) -> str:
    """One order of `listing`, paid, completed and past its return window, so it can be paid out."""
    window = require_return_wait()
    seen = len(rows(w, seller, SETTLEMENT, price))
    order_id, tx_id = place_and_pay(w, b, listing)
    wait_rows(w, seller, SETTLEMENT, price, seen + 1)
    before = held(w, seller)
    assert before > 0, f"the fresh sale is not held: {ledger(w, seller)}"
    ship_and_complete(w, seller, b, order_id)
    wait_released(w, seller, before, window + SETTLE_WAIT_S)
    w.data.setdefault("tx", {})[order_id] = tx_id
    return order_id


def message_of(resp: httpx.Response) -> str:
    try:
        return str(resp.json().get("message", ""))
    except ValueError:
        return resp.text


def describe(resp: httpx.Response) -> dict[str, Any]:
    return {"status": resp.status_code, "code": code_of(resp), "body": resp.text[:300]}
