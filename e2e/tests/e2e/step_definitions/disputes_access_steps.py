"""Dispute access control (port-security-hardening, dispute-and-qa-access).

Drives CreateDispute through the gateway: a stranger names the rejected return of another buyer.
"""

from __future__ import annotations

import httpx
import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import dde_support as d
from tests.e2e.support import oic_order_support as o
from tests.e2e.support.oic_order_support import ORDER, OicWorld, ok, post


@pytest.fixture
def access():
    w = OicWorld()
    w.data.update(returns={})
    return w


@given("a buyer who placed an order on a seller's listing")
def buyer_with_order(access: OicWorld) -> None:
    d.parties(access)
    d.order_with_return(access, "o1", "rejected", "r1")


@given("a second buyer who did not place the order")
def second_buyer(access: OicWorld) -> None:
    o.register(access, "stranger", "buyer")


@when("a buyer who did not place the order opens a dispute on it")
def stranger_opens_dispute(access: OicWorld) -> None:
    access.responses["call"] = d.create_dispute(
        access, access.actors["stranger"], access.orders["o1"], access.data["returns"]["r1"]
    )


@then(parsers.parse("the gateway answers HTTP {status:d}"))
def gateway_answers(access: OicWorld, status: int) -> None:
    resp: httpx.Response = access.responses["call"]
    assert resp.status_code == status, f"expected {status}, got {resp.status_code}: {resp.text}"


@then("the buyer still reads a dispute as allowed on that return")
def still_allowed(access: OicWorld) -> None:
    body = {"orderId": access.orders["o1"]}
    undos = ok(post(access, access.actors["buyer"], ORDER, "ListOrderUndos", body))["undos"]
    mine = [u for u in undos if u.get("returnId") == access.data["returns"]["r1"]]
    assert len(mine) == 1 and mine[0]["stage"] == "UNDO_STAGE_RETURN_REJECTED", undos
    assert "UNDO_ACTION_DISPUTE" in mine[0].get("allowedActions", []), mine
