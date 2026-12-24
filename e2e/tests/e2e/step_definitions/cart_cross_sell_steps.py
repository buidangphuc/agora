"""Steps for recommendations/cart_cross_sell.feature (change recsys-cart-cross-sell), through the gateway.

Black box: the catalogue is seeded in the serving Qdrant collection and Redis popular list with
`visible=true` on every candidate (see support/cart_cross_sell_support.py); answers are read through
the gateway as the logged-in buyer and compared with Qdrant's own similarity scores.
"""

from __future__ import annotations

from typing import Any

from pytest_bdd import given, then, when

from src.api.services.recommendation_service import (
    CONTEXT_CART,
)
from tests.e2e.flows import recsys_stock_flow as rsf
from tests.e2e.support import cart_cross_sell_support as cx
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
