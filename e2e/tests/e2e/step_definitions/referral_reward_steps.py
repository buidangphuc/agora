from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import parcel_support
from tests.e2e.support import prm_rma_support as rma
from tests.e2e.support import referral_support as rf

CONSUME_WAIT_S = 60.0
SELLER = "refseller"
LISTING = "REFL"
PRICE = 600000


def _n(body: dict, key: str) -> int:
    return int(body.get(key) or 0)


def _rewards(oic, name: str) -> list[dict]:
    body = s.ok(
        s.post(
            oic, oic.actors[name], rf.REFERRAL, "ListReferralRewards", {"page": {"pageSize": 50}}
        )
    )
    return body.get("rewards", [])


def _status(row: dict) -> str:
    return str(row.get("status", "")).replace("REFERRAL_REWARD_STATUS_", "")


def _poll(fn, ok, wait_s: float):
    deadline = time.monotonic() + wait_s
    value = fn()
    while not ok(value) and time.monotonic() < deadline:
        time.sleep(0.5)
        value = fn()
    return value


def _complete_order(oic, name: str) -> str:
    buyer = oic.actors[name]
    seller = oic.actors[SELLER]
    order_id = ol.place(oic, buyer, LISTING, 1, "PAYMENT_METHOD_COD")
    ol.ship(oic, order_id, seller)
    parcel_support.receive((order_id, buyer.token))
    s.wait_status(oic, buyer, order_id, s.COMPLETED)
    oic.data.setdefault("ref_orders", {}).setdefault(name, []).append(order_id)
    return order_id


@given("a seller with a stocked listing for referral orders")
def given_seller(oic) -> None:
    seller = s.register(oic, SELLER, "seller")
    s.create_listing(oic, LISTING, seller, 50, price=PRICE)


@given(parsers.parse('an inviter "{name}" with a referral code'))
def given_inviter(oic, name: str) -> None:
    actor = s.register(oic, name, "buyer")
    oic.data.setdefault("ref_codes", {})[name] = rf.create_code(oic, actor)


@given(parsers.parse('"{name}" registered through the gateway with the code of "{inviter}"'))
def given_registered_with_code(oic, name: str, inviter: str) -> None:
    s.register(oic, name, "buyer", referral_code=oic.data["ref_codes"][inviter])
    rf.wait_invited(oic, oic.actors[inviter], 1)


@given(parsers.parse('"{name}" completed an order'))
@when(parsers.parse('"{name}" completes an order'))
def when_complete(oic, name: str) -> None:
    _complete_order(oic, name)


@when(
    parsers.parse(
        '"{name}" returns that whole order, the shop refunds it in cash and "{same}" confirms the cash'
    )
)
def when_return(oic, name: str, same: str) -> None:
    window = get_settings().return_window_s
    assert window < CONSUME_WAIT_S, (
        f"RETURN_WINDOW is {window:.0f}s, not below the {CONSUME_WAIT_S:.0f}s this scenario waits: "
        "the reward is voided only after it"
    )
    buyer, seller = oic.actors[name], oic.actors[SELLER]
    order_id = oic.data["ref_orders"][name][-1]
    asked = s.ok(rma.request_return(oic, buyer, order_id, None, "e2e referral return"))
    return_id = asked["returnRequest"]["id"]
    rma.approve(oic, seller, return_id)
    s.ok(rma.decide_return(oic, seller, return_id, rma.REFUND_NOW))
    s.ok(rma.report_cash_paid(oic, seller, return_id))
    s.ok(rma.confirm_cash_received(oic, oic.actors[same], return_id))


@given(parsers.parse('"{name}" shows pending_xu {pending:d} and released_xu {released:d}'))
@then(parsers.parse('"{name}" shows pending_xu {pending:d} and released_xu {released:d}'))
def then_totals(oic, name: str, pending: int, released: int) -> None:
    got = _poll(
        lambda: rf.summary(oic, oic.actors[name]),
        lambda b: _n(b, "pendingXu") == pending and _n(b, "releasedXu") == released,
        CONSUME_WAIT_S,
    )
    assert (_n(got, "pendingXu"), _n(got, "releasedXu")) == (pending, released), got


@then(parsers.parse('"{name}" lists exactly one {status} reward of {amount:d} xu'))
def then_one_reward(oic, name: str, status: str, amount: int) -> None:
    rows = _poll(
        lambda: _rewards(oic, name),
        lambda r: len(r) == 1 and _status(r[0]) == status,
        CONSUME_WAIT_S,
    )
    assert len(rows) == 1 and _status(rows[0]) == status, rows
    assert _n(rows[0], "amount") == amount, rows[0]


@then(parsers.parse('"{name}" lists no reward'))
def then_no_reward(oic, name: str) -> None:
    assert _rewards(oic, name) == []
