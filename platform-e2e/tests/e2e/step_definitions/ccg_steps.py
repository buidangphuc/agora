"""Steps for the ai-copilot-grounding scenarios (change ai-copilot-grounding)."""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import ccg_support as c
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World


@given(parsers.parse("the seller has a published listing with stock {stock:d}"))
def own_listing(world: World, stock: int) -> None:
    c.publish(world, "own", stock=stock)


@when(parsers.parse('the seller asks the copilot "{message}" about the listing'))
def ask_own(world: World, message: str) -> None:
    c.bag(world)["resp"] = c.copilot(world, message, s.listing(world, "own").id)


@then("no draft claims the item is available and at least one draft says it is out of stock")
def out_of_stock_drafts(world: World) -> None:
    got = c.drafts(c.bag(world)["resp"])
    assert got, got
    assert not [d for d in got if c.AVAILABILITY.search(d)], got
    assert [d for d in got if c.OUT_OF_STOCK.search(d)], got
