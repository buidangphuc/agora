"""Steps for payment-refund-model / return-refund-settlement (area prm-rma).

Black box through the gateway with real, distinct users (one seller and its buyers per scenario).
The reference of a ledger row (not on the wire) is read with psql. Scenarios that stop payment are
tagged @destructive in the feature.
"""

from __future__ import annotations

import time
import uuid

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.oic_order_support import Actor, OicWorld, ok

_STATUS = {
    "PENDING": r.PENDING,
    "APPROVED": r.APPROVED,
    "REJECTED": r.REJECTED,
    "REFUNDED": r.REFUNDED,
}
_PAYMENT = {"PARTIALLY_REFUNDED": r.PAY_PARTIAL, "REFUNDED": r.PAY_REFUNDED, "PAID": p.PAID}
_W = r"(?:within the settle window )?"


def any_step(pattern):
    """Register one function as a Given, When and Then step (the feature may use And)."""

    def deco(fn):
        for kind in (given, when, then):
            kind(pattern, stacklevel=2)(fn)
        return fn

    return deco


@pytest.fixture
def prm():
    w = OicWorld()
    w.data.update(returns={})
    yield w
    if w.data.get("payment_stopped"):  # never leave the payment service stopped
        stack.start_payment()
        stack.wait_settled("payment")  # the next scenario must not hit a stale IP
        w.data.pop("payment_stopped", None)


def _seller(w: OicWorld) -> Actor:
    return w.actors["seller"]


def _rid(w: OicWorld, name: str) -> str:
    return w.data["returns"][name]


def _order(w: OicWorld) -> str:
    return w.orders["order"]


# ── catalogue and orders ─────────────────────────────────────────────────
@any_step(parsers.parse("a seller with a listing whose order pays {amount:d}"))
def seller_with_listing(prm, amount):
    p.seller_with_listing(prm, amount, "L")
    prm.data["amount"] = amount


@any_step(parsers.parse('"{b}" has paid an order of the listing'))
def has_paid(prm, b):
    order_id, tx_id = p.place_and_pay(prm, p.buyer(prm, b), "L")
    prm.orders["order"] = order_id
    prm.data["tx_id"] = tx_id


@any_step(parsers.parse('"{b}" has paid an order of the listing and the seller is credited'))
def has_paid_credited(prm, b):
    has_paid(prm, b)
    p.wait_rows(prm, _seller(prm), p.SETTLEMENT, prm.data["amount"], 1)


# ── returns ──────────────────────────────────────────────────────────────
@any_step(parsers.parse('"{b}" requests the return "{name}" of {amount:d}'))
def requests_return(prm, b, name, amount):
    reason = f"e2e-{name}-{uuid.uuid4().hex[:6]}"
    ret = r.new_return(prm, prm.actors[b], _order(prm), amount, reason)
    assert ret.get("id"), "the return request was refused"
    assert ret.get("status") == r.PENDING, ret
    prm.data["returns"][name] = ret["id"]


@any_step(parsers.parse('the seller approves the return "{name}"'))
def seller_approves(prm, name):
    r.approve(prm, _seller(prm), _rid(prm, name))


@any_step(parsers.parse('the seller moves the return "{name}" to REFUNDED'))
def seller_refunds(prm, name):
    prm.responses["last"] = r.set_return_status(prm, _seller(prm), _rid(prm, name), r.REFUNDED)
    prm.data["refunded_at"] = time.time()


@any_step(parsers.parse("the seller refunds {amount:d} of the payment directly"))
def seller_direct_refund(prm, amount):
    ok(r.seller_refund(prm, _seller(prm), prm.data["tx_id"], amount))


@then(parsers.re(r'the return "(?P<name>\w+)" reads (?P<status>[A-Z]+)$'))
def return_reads(prm, name, status):
    got = r.return_status(prm, _seller(prm), _rid(prm, name))
    assert got == _STATUS[status], f"return {name} reads {got}, want {_STATUS[status]}"


# ── what the payment service applied ────────────────────────────────────────────
@then(
    parsers.re(
        _W
        + r'the payment read by "(?P<b>\w+)" is (?P<status>[A-Z_]+) with (?P<amount>\d+) refunded'
    )
)
def payment_reads(prm, b, status, amount):
    r.wait_refunded(prm, prm.actors[b], _order(prm), int(amount), _PAYMENT[status])


@then(
    parsers.re(
        r'the payment lists (?P<n>\d+) RETURN refunds? whose source id is the return "(?P<name>\w+)"'
    )
)
def lists_return_refund(prm, n, name):
    tx = p.payment_of(prm, prm.actors["b1"], _order(prm))
    got = r.refunds_of(tx, r.SRC_RETURN)
    assert len(got) == int(n), f"{len(got)} RETURN refund(s), want {n}: {tx.get('refunds')}"
    assert got[0].get("sourceId") == _rid(prm, name), got


# ── the seller's ledger ──────────────────────────────────────────────────
@then(
    parsers.re(
        _W + r"the seller has exactly (?P<n>\d+) REFUND_DEDUCTION of (?P<amount>-\d+) referencing "
        r'the return "(?P<name>\w+)"'
    )
)
def one_deduction(prm, n, amount, name):
    ref = f"return:{_rid(prm, name)}"
    deadline = time.monotonic() + p.SETTLE_WAIT_S
    got: list[dict] = []
    while time.monotonic() < deadline:
        got = [d for d in r.deductions(prm, _seller(prm)) if d["reference"] == ref]
        if len(got) >= int(n):
            break
        time.sleep(0.5)
    assert len(got) == int(n), f"{len(got)} deduction(s) of {ref}, want {n}: {got}"
    assert all(d["amount"] == int(amount) for d in got), got


def _count(got: int, want: int) -> None:
    assert got == want, f"{got} ORDER_SETTLEMENT row(s), want {want}"


# ── the payment service lifecycle (destructive lane) ────────────────────────────
@any_step("payment is stopped")
def stop_payment(prm):
    stack.stop_payment()
    prm.data["payment_stopped"] = True


@any_step("payment is started again")
def start_payment(prm):
    stack.start_payment()
    prm.data.pop("payment_stopped", None)
    p.wait_payment_up(prm, _seller(prm))
