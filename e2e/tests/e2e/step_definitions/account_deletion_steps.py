"""identity-account-deletion: request, status and obligations.

Black box through the gateway (Connect JSON). See `account_deletion_support`.
"""

from __future__ import annotations

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from tests.e2e.support import account_deletion_support as ad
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
    resp = ad.request_deletion(user["token"], user["password"] if password is None else password)
    x = _x(world)
    x.update(resp=resp, request_user=name)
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


# ── when: calls ──────────────────────────────────────────────────────────────
@when(parsers.parse('"{name}" requests account deletion with the correct password'))
def request_correct(world: World, name: str) -> None:
    _request(world, name)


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
