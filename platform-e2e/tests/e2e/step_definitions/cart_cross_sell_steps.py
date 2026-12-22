"""Steps for recommendations/cart_cross_sell.feature (change recsys-cart-cross-sell), through the gateway.

Black box: the catalogue is seeded in the serving Qdrant collection and Redis popular list with
`visible=true` on every candidate (see support/cart_cross_sell_support.py); answers are read through
the gateway as the logged-in buyer and compared with Qdrant's own similarity scores.
"""

from __future__ import annotations

from typing import Any

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.api.services.recommendation_service import (
    CONTEXT_CART,
)
from src.constants import PageName, timeouts
from src.pages import CartPage
from tests.e2e.flows import recsys_stock_flow as rsf
from tests.e2e.support import cart_cross_sell_support as cx
from tests.e2e.support import cart_selection_support as cs
from tests.e2e.support import d2_support as d2
from tests.e2e.support.world import World


def _std(world: World) -> cx.Standard:
    return cx.state(world)["std"]


def _answer(world: World) -> dict[str, Any]:
    return cx.state(world)["answer"]


def _ask(
    world: World,
    payload: dict[str, Any],
    accept,
    what: str,
) -> None:
    c = cx.state(world)
    c["payload"] = payload
    c["answer"] = cx.recommend_until(world, payload, accept, what)


def _cart_payload(context: list[str], **extra: Any) -> dict[str, Any]:
    return {"context": CONTEXT_CART, "contextListingIds": context, **extra}


@given(
    "a cross-sell catalogue where cart listings A and B each have ten similar listings from ten different sellers"
)
def cx_catalogue(world: World) -> None:
    rsf.ensure_serving_generation(world)
    std = cx.Standard(cx.Catalogue(world))
    cx.state(world)["std"] = std
    rsf.seed_stock(
        world,
        [
            std.a,
            std.b,
            *std.a_cluster,
            *std.b_cluster,
            *std.popular_c,
            *std.popular_d,
            std.popular_none,
        ],
    )


@when(
    "Recommend for cart_cross_sell is called through the gateway with the context listings A and B"
)
def cx_ask_a_b(world: World) -> None:
    std = _std(world)
    contexts = [std.a, std.b]
    _ask(
        world,
        _cart_payload(contexts),
        cx.accepts(std.similar_allowed(contexts)),
        "cart_cross_sell with context A and B",
    )
    cx.state(world)["contexts"] = contexts


@then("the response holds at most 8 items in descending score")
def cx_at_most_eight(world: World) -> None:
    items = cx.ranked(_answer(world))
    assert 1 <= len(items) <= cx.RESULT_LIMIT, f"{len(items)} items: {items}"
    scores = [float(item["score"]) for item in items]
    assert scores == sorted(scores, reverse=True), scores


@then("every item is a neighbour of the context listings")
def cx_neighbours(world: World) -> None:
    std = _std(world)
    contexts = cx.state(world)["contexts"]
    ids = cx.ids_of(_answer(world))
    allowed = std.similar_allowed(contexts)
    assert ids, "the response holds no item"
    assert set(ids) <= allowed, f"not neighbours of {contexts}: {sorted(set(ids) - allowed)}"


@then("the item scores are in descending order")
def cx_scores_descending(world: World) -> None:
    scores = [float(item["score"]) for item in cx.ranked(_answer(world))]
    assert scores, "the response holds no item"
    assert all(a >= b for a, b in zip(scores, scores[1:], strict=False)), scores


def _cart_page(world: World) -> CartPage:
    return world.get_page(PageName.CART)


def _row_ids(world: World) -> list[str]:
    row = _cart_page(world).cross_sell
    hrefs = row.cards.evaluate_all("els => els.map(e => e.getAttribute('href') || '')")
    return [h.rsplit("/", 1)[-1] for h in hrefs if "/listing/" in h]


@given("a buyer has a cart line and two similar listings are indexed for recommendations")
def cx_ui_seed(world: World) -> None:
    user = d2.seed_buyer(world)
    cart_shop, first, second = (d2.seed_shop(price=200_000, stock=50) for _ in range(3))
    cs.add(user.token, cart_shop["listing_id"])
    rsf.ensure_serving_generation(world)
    cat = cx.Catalogue(world)
    category = f"cx-{cat.run}-cat"
    cat.add(
        cart_shop["listing_id"],
        cx.unit(cat.dim, {0: 1.0}),
        seller_id=cart_shop["seller_id"],
        category_id=category,
    )
    for n, shop in enumerate((first, second)):
        cat.add(
            shop["listing_id"],
            cx.unit(cat.dim, {0: 1.0, 2: 0.03 * (n + 1)}),
            seller_id=shop["seller_id"],
            category_id=category,
        )
    cat.set_popular([])
    similar = {first["listing_id"], second["listing_id"]}
    cx.state(world).update(
        cart_listing=cart_shop["listing_id"], similar=similar, buyer=user, cat=cat
    )
    cx.warm_up(world, _cart_payload([cart_shop["listing_id"]]))


@when("the buyer opens the cart")
def cx_ui_open_cart(world: World) -> None:
    world.navigate_to(PageName.CART)


@then("the cross-sell row is shown with between 1 and 8 listings")
def cx_ui_row_shown(world: World) -> None:
    row = _cart_page(world).cross_sell
    expect(row.heading).to_be_visible(timeout=timeouts.LONG)
    expect(row.cards.first).to_be_visible(timeout=timeouts.LONG)
    assert 1 <= row.card_count() <= cx.RESULT_LIMIT, row.card_count()


@then("none of the row listings is a cart line and every one is a similar listing")
def cx_ui_row_content(world: World) -> None:
    c = cx.state(world)
    shown = set(_row_ids(world))
    assert shown, "the cross-sell row rendered no listing card"
    assert c["cart_listing"] not in shown, f"a cart line is in the row: {shown}"
    assert shown <= c["similar"], f"listings outside the similar ones: {shown - c['similar']}"
