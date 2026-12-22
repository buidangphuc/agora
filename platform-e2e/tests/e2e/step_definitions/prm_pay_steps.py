# ruff: noqa: F811
"""Steps for payment-refund-model (area prm-pay): payment-cumulative-refunds and the modified
seller-refund-deduction / seller-payout-holdback scenarios.

Written from the spec ahead of the code. Refunds go through the gateway as the order's seller with
explicit refund ids (symbolic names like "R1" map to unique real ids). Concurrency scenarios release
their calls together through `oic_order_support.race`. The migration scenarios use a scratch
database (`prm_pay_stack`) and a throwaway team-payment: they are @destructive (serial lane).
The generic plp steps (seller/buyer/paid orders/cancel/sentinel/ledger counts) are reused from
`plp_steps`.
"""

from __future__ import annotations

import re
import uuid

import pytest
from pytest_bdd import parsers

from tests.e2e.step_definitions.plp_steps import (  # noqa: F401  (plp fixture is shared)
    _actor,
    _last,
    _paid,
    _seller,
    any_step,
    plp,
)
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_pay_stack as scratch_stack
from tests.e2e.support import prm_pay_support as r
from tests.e2e.support.oic_order_support import OicWorld

_NUMBERS = {"no": 0, "one": 1, "two": 2, "three": 3, "four": 4}


def _n(text: str) -> int:
    return _NUMBERS[text] if text in _NUMBERS else int(text)


def _tx(w: OicWorld, buyer_name: str = "b1") -> dict:
    return p.payment_of(w, _actor(w, buyer_name), w.orders["order"])


# ── refunds through the gateway, with refund ids ─────────────────────────
@any_step(parsers.parse("the seller refunds {amount:d} of the payment with a fresh refund id"))
def refund_fresh(plp, amount):
    plp.responses["last"] = p.refund(plp, _seller(plp), _paid(plp)["tx"], amount)
    plp.data["last_call"] = (amount, "e2e", plp.data["last_refund_id"])


@any_step(
    parsers.re(
        r'the seller refunds (?P<amount>\d+) of the payment with refund id "(?P<name>[^"]+)"'
        r'(?: and reason "(?P<reason>[^"]+)")?$'
    )
)
def refund_named(plp, amount, name, reason):
    amount, reason = int(amount), reason or "e2e"
    plp.responses["last"] = r.refund_named(
        plp, _seller(plp), _paid(plp)["tx"], amount, name, reason
    )
    plp.data["last_call"] = (amount, reason, r.refund_id_named(plp, name))


# ── what the payment reports ─────────────────────────────────────────────
@any_step(
    parsers.re(
        r'(?:within the settle window )?the payment read by "(?P<b>[^"]+)" reads (?P<st>[A-Z_]+) '
        r"with a refunded amount of (?P<amt>\d+)(?: and (?P<n>\d+|no) refunds?)?$"
    )
)
def payment_reads(plp, b, st, amt, n):
    tx = r.wait_payment_state(
        plp, _actor(plp, b), plp.orders["order"], r.status_name(st), int(amt), _n(n) if n else None
    )
    plp.data["tx_read"] = tx


@any_step(
    parsers.re(
        r'the payment read by "(?P<b>[^"]+)" lists (?P<n>\d+) refunds with source (?P<src>[A-Z_]+), '
        r"source ids (?P<ids>\"[^\"]+\"(?: and \"[^\"]+\")*) and requested and applied amounts of "
        r"(?P<amts>\d+(?: and \d+)*)$"
    )
)
def payment_lists_detail(plp, b, n, src, ids, amts):
    names = re.findall(r'"([^"]+)"', ids)
    amounts = [int(a) for a in amts.split(" and ")]
    assert len(names) == len(amounts) == int(n), (names, amounts, n)
    tx = _tx(plp, b)
    got = r.refunds_of(tx)
    assert len(got) == int(n), f"want {n} refunds: {r.describe_tx(tx)}"
    for ref, name, amount in zip(got, names, amounts, strict=True):
        assert ref.get("source") == r.source_name(src), f"source of {ref}"
        assert ref.get("sourceId") == r.refund_id_named(plp, name), f"source id of {ref}"
        assert int(ref.get("requestedAmount", 0)) == amount, f"requested amount of {ref}"
        assert r.refund_amount(ref) == amount, f"applied amount of {ref}"
        assert ref.get("id"), f"refund without an id: {ref}"
        assert ref.get("createdAt"), f"refund without a creation time: {ref}"


@any_step(parsers.parse('the first refund of the payment read by "{b}" has reason "{reason}"'))
def first_refund_reason(plp, b, reason):
    refunds = r.refunds_of(_tx(plp, b))
    assert refunds and refunds[0].get("reason") == reason, f"first refund: {refunds[:1]}"


# ── ledger references ────────────────────────────────────────────────────
@any_step(parsers.re(r"the seller's REFUND_DEDUCTION entries are (?P<amts>-?\d+(?: and -?\d+)*)$"))
def deductions_are(plp, amts):
    wanted = [int(x) for x in re.findall(r"-?\d+", amts)]
    plp.data["deductions"] = r.wait_deduction_amounts(plp, _seller(plp), wanted)
    p.quiet(plp, lambda: r.wait_deduction_amounts(plp, _seller(plp), wanted, timeout=0))


@any_step("each REFUND_DEDUCTION entry references the refund it deducts")
def references_refunds(plp):
    deds = r.deductions(plp, _seller(plp))
    r.check_references(deds, _tx(plp))


@any_step("the REFUND_DEDUCTION entry references the cancel refund of the order")
def deduction_references_cancel(plp):
    deds = r.deductions(plp, _seller(plp))
    want = f"cancel:{plp.orders['order']}"
    got = [r.reference_of(e) for e in deds]
    assert got == [want], f"deduction references {got}, want {[want]}"


@any_step("the seller's ledger shows the ORDER_SETTLEMENT referencing the payment id")
def settlement_references_payment(plp):
    credits = p.rows(plp, _seller(plp), p.SETTLEMENT)
    tx_id = _paid(plp)["tx"]
    got = [r.reference_of(e) for e in credits]
    assert tx_id in got, f"ORDER_SETTLEMENT references {got}, want the payment id {tx_id}"


@any_step("the seller's balance is back to its value before the payment")
def balance_back(plp):
    p.wait_balance(plp, _seller(plp), plp.data["balance0"])


# ── who can read the payment ─────────────────────────────────────────────


# ── migration scenarios: scratch database and throwaway team-payment ─────
@pytest.fixture
def scratch():
    db = scratch_stack.ScratchDb()
    yield db
    db.drop()


def _tag(plp) -> str:
    return plp.data.setdefault("scratch_tag", uuid.uuid4().hex[:8])
