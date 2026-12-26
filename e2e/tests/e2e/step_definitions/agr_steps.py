"""Steps for ai/assistant_grounding.feature (change ai-assistant-grounding, spec ai-assistant-grounding)."""

from __future__ import annotations

from pytest_bdd import given, then, when

from tests.e2e.support import agr_support as a
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World


@when(
    "a seller publishes a listing with stock 5 and a buyer asks the assistant for its unique title"
)
def publish_and_ask(world: World) -> None:
    w = a.word(world)
    a.publish(world, "L", f"{w} blender", price=123_000, stock=5)
    a.bag(world)["resp"] = a.wait_returned(world, w, "L")


@then(
    "the response has a product card whose listing id, title and price equal that listing's domain values"
)
def card_equals_domain(world: World) -> None:
    listed = s.listing(world, "L")
    domain = a.domain_listing(listed.id)
    card = next(c for c in a.cards(a.bag(world)["resp"]) if c["listingId"] == listed.id)
    assert card["title"] == domain["title"] == listed.title, (card, domain)
    assert int(card["price"]) == int(domain["price"]) == 123_000, (card, domain)


@given("the assistant returns a published in-stock control listing")
def control_listing(world: World) -> None:
    w = a.word(world)
    a.publish(world, "keep", f"{w} control")
    a.bag(world)["resp"] = a.wait_returned(world, w, "keep")


@given("a published listing with stock 0 shares the control listing's title word")
def out_of_stock_listing(world: World) -> None:
    a.publish(world, "oos", f"{a.word(world)} soldout", stock=0)
    a.wait_searchable(world, "oos", strict=False)


@then(
    "the response contains no product card for the listing with stock 0 and still has the control card"
)
def no_oos_card(world: World) -> None:
    ids = a.card_ids(a.bag(world)["resp"])
    assert s.listing(world, "keep").id in ids, ids
    assert s.listing(world, "oos").id not in ids, ids


@when("a buyer asks the assistant for that title word")
def ask_word(world: World) -> None:
    a.bag(world)["resp"] = a.ask(world, a.word(world))
