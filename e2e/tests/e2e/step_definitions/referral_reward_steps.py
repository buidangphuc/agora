from __future__ import annotations

import time
import uuid

from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import legal_versions as legal
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import prm_rma_support as rma
from tests.e2e.support import referral_events_support as rev

REFERRAL = "/platform.referral.v1.ReferralService"
ATTRIBUTION_WAIT_S = 10.0
CONSUME_WAIT_S = 15.0
CONSUME_SETTLE_S = 6.0
SELLER = "refseller"
LISTING = "REFL"
PRICE = 600000


def _tap(oic) -> rev.ReferralEventsTap:
    if "ref_tap" not in oic.data:
        oic.data["ref_tap"] = rev.ReferralEventsTap()
    return oic.data["ref_tap"]


def _n(body: dict, key: str) -> int:
    return int(body.get(key) or 0)


def _summary(oic, name: str) -> dict:
    return s.ok(s.post(oic, oic.actors[name], REFERRAL, "GetMyReferral", {}))


def _rewards(oic, name: str) -> list[dict]:
    body = s.ok(
        s.post(oic, oic.actors[name], REFERRAL, "ListReferralRewards", {"page": {"pageSize": 50}})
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


def _register(oic, name: str, code: str | None = None) -> s.Actor:
    body = {
        "username": f"ref_{uuid.uuid4().hex[:10]}",
        "password": get_settings().seed_password,
        "role": "buyer",
        **legal.versions(),
    }
    if code is not None:
        body["referralCode"] = code
    resp = s.post(oic, None, s.AUTH, "Register", body)
    token = (s.ok(resp).get("result") or {}).get("token", "")
    assert token, f"register {name}: {resp.text[:300]}"
    actor = s.Actor(body["username"], token, "buyer", s._sub(token))
    oic.actors[name] = actor
    return actor


def _complete_order(oic, name: str) -> str:
    buyer = oic.actors[name]
    seller = oic.actors[SELLER]
    order_id = ol.place(oic, buyer, LISTING, 1, "PAYMENT_METHOD_COD")
    ol.ship(oic, order_id, seller)
    s.ok(s.post(oic, buyer, s.ORDER, "ConfirmReceipt", {"id": order_id}))
    s.wait_status(oic, buyer, order_id, s.COMPLETED)
    oic.data.setdefault("ref_orders", {}).setdefault(name, []).append(order_id)
    oic.data.setdefault("ref_completed_at", {})[order_id] = time.time()
    return order_id


@given("the referral events topic is being observed")
def given_tap(oic) -> None:
    _tap(oic)


@given("a seller with a stocked listing for referral orders")
def given_seller(oic) -> None:
    seller = s.register(oic, SELLER, "seller")
    s.create_listing(oic, LISTING, seller, 50, price=PRICE)


@given(parsers.parse('an inviter "{name}" with a referral code'))
def given_inviter(oic, name: str) -> None:
    actor = s.register(oic, name, "buyer")
    body = s.ok(s.post(oic, actor, REFERRAL, "CreateReferralCode", {}))
    assert body.get("code"), body
    oic.data.setdefault("ref_codes", {})[name] = body["code"]


@when(parsers.parse('"{name}" registers through the gateway with the code of "{inviter}"'))
def when_register_with_code(oic, name: str, inviter: str) -> None:
    _tap(oic)
    actor = _register(oic, name, oic.data["ref_codes"][inviter])
    oic.data.setdefault("ref_registered_at", {})[name] = time.time()
    assert actor.user_id


@given(parsers.parse('"{name}" registered through the gateway with the code of "{inviter}"'))
def given_registered_with_code(oic, name: str, inviter: str) -> None:
    when_register_with_code(oic, name, inviter)
    referee = oic.actors[name].user_id
    assert _tap(oic).wait_for(
        rev.ATTRIBUTED, referee, ATTRIBUTION_WAIT_S
    ), f"ReferralAttributed for {name} not observed before the order"


@given(parsers.parse('"{name}" completed an order'))
@when(parsers.parse('"{name}" completes an order'))
def when_complete(oic, name: str) -> None:
    _complete_order(oic, name)


@when(parsers.parse('"{name}" requests a return on that order'))
def when_return(oic, name: str) -> None:
    order_id = oic.data["ref_orders"][name][-1]
    oic.data["ref_return"] = rma.request_return(
        oic, oic.actors[name], order_id, None, "e2e referral return"
    )
    s.ok(oic.data["ref_return"])


@given(parsers.parse('"{name}" shows pending_xu {pending:d} and released_xu {released:d}'))
@then(parsers.parse('"{name}" shows pending_xu {pending:d} and released_xu {released:d}'))
def then_totals(oic, name: str, pending: int, released: int) -> None:
    got = _poll(
        lambda: _summary(oic, name),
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
