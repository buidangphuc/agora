"""Seller wallet access control (IDOR regression).

Drives the wallet RPCs through the gateway Connect API and asserts the status
payment produced: 200 owner (and admin reads), 403 anyone else. "a signed-in
seller" (registers a fresh seller, stores its token and id) comes from
seller_analytics_access_steps; "an admin is logged in" from common_steps.
"""

from __future__ import annotations

import httpx
from pytest_bdd import given, parsers, then, when

from src.utils import data as fake
from tests.e2e.support.world import World

PASSWORD = "Sup3r-secret-pass!"


@given("a signed-in buyer acting against that seller")
def buyer_acting_against_seller(world: World) -> None:
    username = fake.unique_username()
    token = world.service_factory.auth.register(username, PASSWORD, role="buyer")
    world.service_factory.set_token(token)


def _seller_id(world: World) -> str:
    return world.state.extra["seller_id"]


@when("the buyer requests the seller's ledger")
def request_foreign_ledger(world: World) -> None:
    world.state.extra["wallet_resp"] = world.service_factory.payment.ledger_response(
        _seller_id(world)
    )


@then(parsers.parse("the wallet call returns {status:d}"))
def wallet_call_returns(world: World, status: int) -> None:
    resp: httpx.Response = world.state.extra["wallet_resp"]
    assert resp.status_code == status, f"expected {status}, got {resp.status_code}: {resp.text}"
