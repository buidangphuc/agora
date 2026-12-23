"""Steps for payment-settlement-commission (initiative monetization).

Black box through the gateway: orders are placed with real shop and platform vouchers and paid
online, the seller's ledger is read with `ListLedgerEntries`, the breakdown with
`GetOrderSettlement`, the store constraints through psql into payment_db, replays through the
real `order.events` topic. Built on the multishop checkout steps (vouchers, cart, placing) and the
payment-ledger steps (`plp_steps`): one world serves both, `plp` is an alias of `msw`.
Amounts the spec states for a 30000 shipping fee follow the stack's quoted fee (35000) here: the
commission base excludes shipping, so commissions match the spec; payments and credits are
compared with the order's own total.
"""

from __future__ import annotations

import httpx
import pytest
from pytest_bdd import given, parsers, then

from tests.e2e.step_definitions.order_multishop_checkout_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.order_multishop_checkout_steps import _placed
from tests.e2e.step_definitions.order_multishop_checkout_steps import place as _place_when
from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import (
    _last,
    _paid,
    _record_paid,
    _seller,
    any_step,
)
from tests.e2e.step_definitions.prm_pay_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.seller_fee_charge_steps import *  # noqa: F401,F403
from tests.e2e.support import multishop_support as ms
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as p

COMMISSION = "COMMISSION"


@pytest.fixture
def plp(msw):
    msw.data.update(paid=[], credited=[], inserted=[])
    yield msw
    for row_id in msw.data.get("inserted", []):
        stack.psql(f"DELETE FROM wallet_ledger WHERE id = {stack.sql_lit(row_id)}", check=False)


def _facts(w: o.OicWorld) -> dict:
    return w.data["psc"]


def _principal(w: o.OicWorld, who: str) -> o.Actor | None:
    if who == "the seller":
        return _seller(w)
    if who == "another seller":
        return w.actors.get("other-seller") or o.register(w, "other-seller", "seller")
    if who == "an admin":
        return w.actors.get("admin") or o.login_admin(w)
    if who == "an anonymous caller":
        return None
    return w.actors[who.strip('"')]


def _get_settlement(w: o.OicWorld, who: str, order_id: str) -> httpx.Response:
    return o.post(w, _principal(w, who), o.PAYMENT, "GetOrderSettlement", {"orderId": order_id})


def _fields(resp: httpx.Response) -> dict[str, int]:
    body = o.ok(resp)
    return {
        k: int(body.get(k, 0) or 0)
        for k in (
            "credited",
            "commission",
            "commissionReversed",
            "refundDeducted",
            "net",
            "commissionRateBps",
        )
    }


@given("the call succeeds")
def call_succeeds_given(plp):
    resp = _last(plp)
    assert resp.status_code == 200, f"expected success, got {p.describe(resp)}"


@given(parsers.parse('"{label}" places the order with the same selection'))
def places_given(msw, label):
    _place_when(msw, label)


@any_step(parsers.parse('the seller of shop "{shop}" is the settling seller'))
def settling_seller(plp, shop):
    plp.actors["seller"] = plp.actors[f"shop-{shop}"]
    plp.data["balance0"] = p.balance(plp, _seller(plp))


@any_step(parsers.parse('"{label}" pays the first placed order online and the seller is credited'))
def pay_first_credited(plp, label):
    buyer = plp.actors[label]
    order_id = _placed(plp, label)[0]["id"]
    tx_id = p.pay(plp, buyer, order_id)
    o.wait_status(plp, buyer, order_id, o.PAID)
    order = o.get_order(plp, buyer, order_id)
    total = ms.n(order.get("totalAmount"))
    credit = total + ms.n(order.get("platformDiscountAmount"))
    plp.data["psc"] = {"order": order_id, "total": total, "credit": credit, "buyer": label}
    _record_paid(plp, "shop-A", total, order_id, tx_id)
    plp.data["last_rows"] = p.wait_rows(plp, _seller(plp), p.SETTLEMENT, credit, 1)
    plp.data["credited"].append(credit)


@then("the seller's ORDER_SETTLEMENT entry is the order's total amount plus its platform discount")
def settlement_entry_is_credit(plp):
    credit = _facts(plp)["credit"]
    got = p.rows(plp, _seller(plp), p.SETTLEMENT, credit)
    assert len(got) == 1, f"want one ORDER_SETTLEMENT of {credit}: {p.ledger(plp, _seller(plp))}"


@then(parsers.parse("the seller's balance is the order's credit minus {amount:d}"))
def balance_is_credit_minus(plp, amount):
    want = _facts(plp)["credit"] - amount
    got = p.balance(plp, _seller(plp)) - plp.data["balance0"]
    assert got == want, f"balance grew by {got}, want {want}: {p.ledger(plp, _seller(plp))}"


@then(
    parsers.parse("exactly {n:d} COMMISSION entry of -{amount:d} references the credited payment")
)
def one_commission_references_payment(plp, n, amount):
    rows = p.wait_rows(plp, _seller(plp), COMMISSION, -amount, n)
    assert len(rows) == n, rows
    got = stack.psql(
        f"SELECT reference_id FROM wallet_ledger WHERE id = {stack.sql_lit(rows[-1]['id'])}",
        check=False,
    )
    assert got.stdout.strip() == _paid(plp)["tx"], got.stderr.strip()[:300] or got.stdout


# ── GetOrderSettlement ───────────────────────────────────────────────────
@any_step(
    parsers.re(
        r'(?P<who>the seller|another seller|an admin|an anonymous caller|"[^"]+") '
        r"calls GetOrderSettlement for the order"
    )
)
def calls_get_settlement(plp, who):
    resp = _get_settlement(plp, who, plp.orders["order"])
    plp.responses["last"] = resp
    plp.data.setdefault("settlements", {})[who] = resp


@then(
    parsers.parse(
        "the settlement reports commission {commission:d}, commission reversed {reversed_:d}, "
        "refund deducted {deducted:d} and rate {rate:d} bps"
    )
)
def settlement_reports(plp, commission, reversed_, deducted, rate):
    got = _fields(_last(plp))
    want = {
        "commission": commission,
        "commissionReversed": reversed_,
        "refundDeducted": deducted,
        "commissionRateBps": rate,
    }
    assert {k: got[k] for k in want} == want, got


@then("the settlement credited amount is the order's total amount plus its platform discount")
def settlement_credited(plp):
    assert _fields(_last(plp))["credited"] == _facts(plp)["credit"]


@then("the settlement net equals the seller's balance growth")
def settlement_net_is_balance(plp):
    net = _fields(_last(plp))["net"]
    grew = p.balance(plp, _seller(plp)) - plp.data["balance0"]
    assert net == grew, f"net {net}, balance grew by {grew}: {p.ledger(plp, _seller(plp))}"


# ── refunds ──────────────────────────────────────────────────────────────


# ── held net of commission ───────────────────────────────────────────────
# ── store constraints ────────────────────────────────────────────────────
