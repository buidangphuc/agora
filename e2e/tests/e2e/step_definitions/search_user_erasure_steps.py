"""Steps for search/search_user_erasure.feature (change listing-stock-and-tracking-integrity)."""

from __future__ import annotations

import uuid

from pytest_bdd import given, parsers, then, when

from tests.e2e.flows.oic_inv_flow import register
from tests.e2e.support import erasure_events_support as erasure
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World


def _buyers(world: World) -> dict:
    return s.ctx(world).extra.setdefault("erasure_buyers", {})


@given(parsers.parse('a buyer "{name}" with a saved search'))
def given_buyer_with_saved_search(world: World, name: str) -> None:
    buyer = register(world, "buyer")
    resp = s.save_search(buyer.token, f"zerase{uuid.uuid4().hex[:10]}")
    s.ok_json(resp)
    _buyers(world)[name] = buyer
    assert len(s.list_saved(buyer.token)) == 1


@when(parsers.parse('a UserErased event for "{name}" is produced'))
def when_user_erased(world: World, name: str) -> None:
    erasure.publish_user_erased(s.subject(_buyers(world)[name].token))


@then(parsers.parse('within {seconds:d} seconds "{name}" has no saved searches'))
def then_no_saved_searches(world: World, seconds: int, name: str) -> None:
    token = _buyers(world)[name].token
    s.eventually(
        lambda: not s.list_saved(token),
        f"the saved searches of {name} to be deleted",
        float(seconds),
    )


@then(parsers.parse('"{name}" still has {count:d} saved search'))
def then_still_has(world: World, name: str, count: int) -> None:
    assert len(s.list_saved(_buyers(world)[name].token)) == count
