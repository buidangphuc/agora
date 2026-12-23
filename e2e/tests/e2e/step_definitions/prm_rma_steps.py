"""Steps for payment-refund-model / return-refund-settlement (area prm-rma).

Black box through the gateway with real, distinct users (one seller and its buyers per scenario).
The `ReturnRefunded` facts and dead letters are read off Kafka (`order.events`, the settlement
DLQ); the reference of a ledger row (not on the wire) is read with psql. Absence assertions are
tail scans or follow a sentinel order of the same seller, whose credit proves the single ordered
settlement consumer has applied (or parked) everything produced before it. Scenarios that stop
payment, replay or hand-produce Kafka records are tagged @destructive in the feature.
"""

from __future__ import annotations

import time
import uuid

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import order_work_support as nw
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.oic_order_support import Actor, OicWorld, code_of, ok, post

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
    w.data.update(returns={}, reasons={}, sentinels=0)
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


def _last(w: OicWorld):
    return w.responses["last"]


# ── catalogue and orders ─────────────────────────────────────────────────
@any_step(parsers.parse("a seller with a listing whose order pays {amount:d}"))
def seller_with_listing(prm, amount):
    p.seller_with_listing(prm, amount, "L")
    prm.data["amount"] = amount


@any_step(parsers.parse('a buyer "{name}"'))
def a_buyer(prm, name):
    p.buyer(prm, name)


@any_step(parsers.parse('"{b}" has paid an order of the listing'))
def has_paid(prm, b):
    order_id, tx_id = p.place_and_pay(prm, p.buyer(prm, b), "L")
    prm.orders["order"] = order_id
    prm.data["tx_id"] = tx_id


@any_step(parsers.parse('"{b}" has paid an order of the listing and the seller is credited'))
def has_paid_credited(prm, b):
    has_paid(prm, b)
    p.wait_rows(prm, _seller(prm), p.SETTLEMENT, prm.data["amount"], 1)


@any_step(parsers.parse('"{b}" cancels the order'))
def cancels(prm, b):
    ok(post(prm, prm.actors[b], r.ORDER, "CancelOrder", {"id": _order(prm), "reason": "e2e"}))


# ── returns ──────────────────────────────────────────────────────────────
@any_step(parsers.parse('"{b}" requests the return "{name}" of {amount:d}'))
def requests_return(prm, b, name, amount):
    reason = f"e2e-{name}-{uuid.uuid4().hex[:6]}"
    ret = r.new_return(prm, prm.actors[b], _order(prm), amount, reason)
    assert ret.get("id"), "the return request was refused"
    assert ret.get("status") == r.PENDING, ret
    prm.data["returns"][name] = ret["id"]
    prm.data["reasons"][name] = reason


@any_step(parsers.parse('the seller approves the return "{name}"'))
def seller_approves(prm, name):
    r.approve(prm, _seller(prm), _rid(prm, name))


@any_step(parsers.parse('the seller moves the return "{name}" to REFUNDED'))
def seller_refunds(prm, name):
    prm.responses["last"] = r.set_return_status(prm, _seller(prm), _rid(prm, name), r.REFUNDED)
    prm.data["refunded_at"] = time.time()


@when(
    parsers.parse('the seller does nothing until the refund deadline of the return "{name}" passes')
)
def refund_deadline_passes(prm, name):
    r.wait_auto_refund(prm, _seller(prm), _rid(prm, name))


@any_step(parsers.parse("the seller refunds {amount:d} of the payment directly"))
def seller_direct_refund(prm, amount):
    ok(r.seller_refund(prm, _seller(prm), prm.data["tx_id"], amount))


@then(parsers.re(r'the return "(?P<name>\w+)" reads (?P<status>[A-Z]+)$'))
def return_reads(prm, name, status):
    got = r.return_status(prm, _seller(prm), _rid(prm, name))
    assert got == _STATUS[status], f"return {name} reads {got}, want {_STATUS[status]}"


@then(parsers.re(r'the call fails with "(?P<code>[a-z_]+)"'))
def call_fails(prm, code):
    got = code_of(_last(prm))
    assert got == code, f"want {code}, got {p.describe(_last(prm))}"


@when("the seller lists the returns of the order through the gateway")
def seller_lists(prm):
    prm.responses["last"] = r.list_returns(prm, _seller(prm), _order(prm))


@then("both returns are listed newest first, each with its reason, refund amount and status")
def listed_newest_first(prm):
    got = ok(_last(prm)).get("returns", [])
    assert [x["id"] for x in got] == [_rid(prm, "R2"), _rid(prm, "R1")], got
    for name, amount in (("R1", 200000), ("R2", 100000)):
        row = next(x for x in got if x["id"] == _rid(prm, name))
        assert row["reason"] == prm.data["reasons"][name], row
        assert int(row["refundAmount"]) == amount, row
        assert row["status"] == r.PENDING, row


# ── order.events facts and dead letters ──────────────────────────────────


@any_step(
    parsers.parse(
        'the ReturnRefunded record of the return "{name}" is produced to order.events again, '
        "byte for byte"
    )
)
def replay(prm, name):
    records = r.wait_fact(_rid(prm, name))
    assert records, f"no ReturnRefunded record of {name} on order.events"
    rec = records[0]
    stack.produce(stack.ORDER_EVENTS_TOPIC, rec["key"], rec["value"], rec["headers"] or None)


@any_step("a sentinel order of the seller is credited")
def sentinel(prm):
    p.settle_sentinel(prm, _seller(prm))


# ── what the payment service applied ────────────────────────────────────────────
@then(
    parsers.re(
        _W
        + r'the payment read by "(?P<b>\w+)" is (?P<status>[A-Z_]+) with (?P<amount>\d+) refunded'
    )
)
def payment_reads(prm, b, status, amount):
    r.wait_refunded(prm, prm.actors[b], _order(prm), int(amount), _PAYMENT[status])


@given(
    parsers.re(
        _W
        + r'the payment read by "(?P<b>\w+)" is (?P<status>[A-Z_]+) with (?P<amount>\d+) refunded'
    )
)
def payment_reads_given(prm, b, status, amount):
    payment_reads(prm, b, status, amount)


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


@then(
    parsers.re(
        r"the payment lists 1 RETURN refund and 1 seller refund whose applied amounts sum to "
        r"(?P<total>\d+)"
    )
)
def lists_return_and_seller(prm, total):
    tx = p.payment_of(prm, prm.actors["b1"], _order(prm))
    returns, sellers = r.refunds_of(tx, r.SRC_RETURN), r.refunds_of(tx, r.SRC_SELLER)
    assert (len(returns), len(sellers)) == (1, 1), tx.get("refunds")
    assert sum(r.applied(x) for x in returns + sellers) == int(total), tx.get("refunds")


@then(parsers.parse('"{b}" has exactly 1 refund notification for the order'))
def one_refund_notification(prm, b):
    link = f"/account/orders/{_order(prm)}"
    nw.wait_count(prm, prm.actors[b], title=r.REFUND_NOTIFICATION, link=link)
    found = nw.settle(prm, prm.actors[b], title=r.REFUND_NOTIFICATION, link=link)
    assert len(found) == 1, found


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


@then(parsers.re(_W + r"the seller's REFUND_DEDUCTION entries sum to (?P<total>-\d+)"))
def deductions_sum(prm, total):
    deadline = time.monotonic() + p.SETTLE_WAIT_S
    got: list[dict] = []
    while time.monotonic() < deadline:
        got = r.deductions(prm, _seller(prm))
        if sum(d["amount"] for d in got) == int(total):
            return
        time.sleep(0.5)
    raise AssertionError(f"REFUND_DEDUCTION rows sum to {sum(d['amount'] for d in got)}: {got}")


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
