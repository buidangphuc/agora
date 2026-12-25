"""identity-account-deletion: request, cancel, status, obligations, sessions, sweeper, gateway.

Black box through the gateway (Connect JSON). See `account_deletion_support` for the two reads that go
around the edge (identity_db SELECT, `identity.events`) and the service-principal grpcurl call.
Erasure scenarios run on the short-window stack (compose/account-deletion.override.yaml).
"""

from __future__ import annotations

import re
import time
import uuid

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import audit_support as aud
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_support as plp
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

SETTLE_WAIT_S = 60.0


def _x(world: World) -> dict:
    return world.state.extra


def _users(world: World) -> dict[str, dict]:
    return _x(world).setdefault("users", {})


def _user(world: World, name: str) -> dict:
    return _users(world)[name]


def _oic(world: World) -> o.OicWorld:
    return _x(world).setdefault("oic", o.OicWorld())


def _from_actor(actor: o.Actor) -> dict:
    user = {"username": actor.username, "password": get_settings().seed_password}
    user.update(ue.login(user))
    return user


def _resp(world: World) -> httpx.Response:
    return _x(world)["resp"]


def _request(world: World, name: str, password: str | None = None) -> httpx.Response:
    user = _user(world, name)
    before = time.time()
    resp = ad.request_deletion(user["token"], user["password"] if password is None else password)
    after = time.time()
    x = _x(world)
    x.update(resp=resp, request_before=before, request_after=after, request_user=name)
    if resp.status_code == 200:
        erase = ad.erase_after_of(ue.body_of(resp))
        x["last_erase"] = erase
        x.setdefault("first_erase", erase)
    return resp


# ── accounts ─────────────────────────────────────────────────────────────────


def _buyer_with_open_order(world: World, name: str) -> dict:
    w = _oic(world)
    plp.seller_with_listing(w, 600_000, name=f"L-{name}")
    buyer = plp.buyer(w, name=f"buyer-{name}")
    o.place_order(w, buyer, f"L-{name}", 1)
    user = _from_actor(buyer)
    _users(world)[name] = user
    return user


@given(parsers.parse('a signed-in buyer "{name}" with an open order'))
def buyer_open_order(world: World, name: str) -> None:
    _buyer_with_open_order(world, name)


def _pay_out_everything(world: World, w: o.OicWorld, seller: o.Actor) -> None:
    amount = plp.balance(w, seller)
    assert amount > 0, plp.ledger(w, seller)
    requested = o.post(
        w,
        seller,
        plp.PAYMENT,
        "RequestPayout",
        {
            "idempotencyKey": uuid.uuid4().hex,
            "amount": amount,
            "bankCode": "VCB",
            "accountNumber": "0123456789",
            "accountName": "NGUYEN VAN A",
        },
    )
    o.ok(requested)
    payouts = plp.payout_history(w, seller)
    assert len(payouts) == 1, payouts
    admin = o.Actor(username="admin", token=aud.admin_token(world), role="admin")
    body = {"payoutId": payouts[0]["id"], "outcome": "PAYOUT_OUTCOME_COMPLETED"}
    o.ok(o.post(w, admin, plp.PAYMENT, "ResolvePayout", body))


@given(
    parsers.parse(
        'a signed-in seller "{name}" whose sale of {price:d} was paid out and then refunded'
    )
)
def seller_in_debt(world: World, name: str, price: int) -> None:
    w = _oic(world)
    listing = f"L-{name}"
    seller = plp.seller_with_listing(w, price, name=listing)
    plp.ensure_verified(w, seller)
    order_id = plp.credit_and_age(w, seller, plp.buyer(w, name=f"buyer-{name}"), listing, price)
    _pay_out_everything(world, w, seller)
    o.ok(plp.refund(w, seller, w.data["tx"][order_id], price))
    assert plp.balance(w, seller) < 0, plp.ledger(w, seller)
    _users(world)[name] = _from_actor(seller)


# ── stack configuration ──────────────────────────────────────────────────────


@given("the stack runs with the short deletion window override")
def short_window(world: World) -> None:
    window, sweep = ad.configured_window_s(), ad.configured_sweep_s()
    assert window == ad.OVERRIDE_WINDOW_S and sweep == ad.OVERRIDE_SWEEP_S, (
        f"identity runs with window={window} sweep={sweep}; start it with "
        "e2e/compose/account-deletion.override.yaml"
    )
    tap = ad.ErasedTap()
    _x(world)["tap"] = tap
    world.add_cleanup(tap.close)


@given(parsers.parse('a signed-in seller "{name}" with an address and two sessions'))
def seller_address_sessions(world: World, name: str) -> None:
    user = ue.register_user("seller", "del_es")
    _address_and_sessions(world, name, user)


def _address_and_sessions(world: World, name: str, user: dict) -> None:
    resp = ue.call(
        "/platform.identity.v1.AddressService/CreateAddress",
        {
            "recipientName": "Nguyen Van A",
            "phone": "0912345678",
            "street": "29 Lieu Giai",
            "city": "Ha Noi",
            "ward": "Phuong Lieu Giai",
            "district": "Quan Ba Dinh",
            "isDefault": True,
        },
        user["token"],
    )
    assert resp.status_code == 200, f"CreateAddress failed: {resp.status_code} {resp.text[:200]}"
    ue.login(user)
    _users(world)[name] = user
    counts = ad.erased_table_counts(user["id"])
    assert counts["addresses"] >= 1 and counts["sessions"] >= 2, counts
    _x(world)["roles_before"] = ad.user_row(user["id"])["roles"]


# ── when: calls ──────────────────────────────────────────────────────────────
@when(parsers.parse('"{name}" requests account deletion with the correct password'))
def request_correct(world: World, name: str) -> None:
    _request(world, name)


# ── when: time and sweeper ───────────────────────────────────────────────────
def _wait_erased(world: World, name: str) -> None:
    user = _user(world, name)
    bound = ad.OVERRIDE_WINDOW_S + 2 * ad.OVERRIDE_SWEEP_S + 15
    deadline = time.monotonic() + bound
    started = time.monotonic()
    while time.monotonic() < deadline:
        if ad.user_row(user["id"])["status"] == "deleted":
            _x(world)["erased_after_s"] = time.time() - _x(world)["request_before"]
            _x(world)["username_before"] = user["username"]
            return
        time.sleep(1)
    raise AssertionError(f"account not erased {time.monotonic() - started:.0f}s after the request")


@when(
    parsers.parse(
        '"{name}" requests account deletion with the correct password and the window passes'
    )
)
def request_and_wait(world: World, name: str) -> None:
    resp = _request(world, name)
    assert resp.status_code == 200, f"request failed: {resp.status_code} {resp.text[:300]}"
    _wait_erased(world, name)


# ── then: responses ──────────────────────────────────────────────────────────
@then(parsers.parse('the call fails with code "{expected}"'))
def call_fails(world: World, expected: str) -> None:
    if "direct" in _x(world) and "resp" not in _x(world):
        code, text = _x(world)["direct"]
        assert code == expected, f"expected {expected}, got {code}: {text[:300]}"
        return
    resp = _resp(world)
    assert resp.status_code >= 400, f"expected failure {expected}, got 200: {resp.text[:300]}"
    assert ad.code(resp) == expected, f"expected {expected}, got {ad.code(resp)}: {resp.text[:300]}"


@then(parsers.parse('the deletion status of "{name}" is not pending'))
def status_not_pending(world: World, name: str) -> None:
    assert not ad.is_pending(_user(world, name)["token"]), f"{name} has a pending deletion"


# ── then: obligations ────────────────────────────────────────────────────────
@then("the failure message names open orders")
def names_orders(world: World) -> None:
    msg = ad.message_of(_resp(world))
    assert ad.names_category(msg, "open orders"), f"message does not name open orders: {msg!r}"
    assert ad.carries_reason(_resp(world), "OPEN_ORDERS"), _resp(world).text[:300]


@then("the failure message names the wallet debt without an amount")
def names_debt(world: World) -> None:
    msg = ad.message_of(_resp(world))
    assert ad.names_category(msg, "wallet debt"), f"message does not name the debt: {msg!r}"
    assert not ad.names_category(msg, "wallet balance"), f"message names a balance: {msg!r}"
    assert not re.search(r"\d", msg), f"message carries an amount: {msg!r}"
    assert ad.carries_reason(_resp(world), "WALLET_DEBT"), _resp(world).text[:300]


# ── then: sweeper ────────────────────────────────────────────────────────────


@then(parsers.parse('the user row of "{name}" has status deleted'))
def user_row_deleted(world: World, name: str) -> None:
    assert ad.user_row(_user(world, name)["id"])["status"] == "deleted"


@then(
    parsers.parse(
        'exactly one UserErased event for "{name}" is on identity.events carrying the roles held before erasure'
    )
)
def one_event_with_roles(world: World, name: str) -> None:
    uid = _user(world, name)["id"]
    events = _x(world)["tap"].wait_for(uid, 20.0)
    assert len(events) == 1, events
    assert events[0]["key"] == uid and events[0]["has_erased_at"], events[0]
    before = {r for r in _x(world)["roles_before"].split(",") if r}
    assert before and set(events[0]["roles"]) == before, (events[0]["roles"], before)
