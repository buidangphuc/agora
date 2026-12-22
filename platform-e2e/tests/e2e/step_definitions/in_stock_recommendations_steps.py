"""Steps for recsys/in_stock_recommendations.feature (change recs-in-stock-filter), through the gateway.

Black box: listings are real (created and sold out through the gateway as a seller, projected into
search by listing.events), the serving Qdrant collection and Redis popular list carry their ids with
`in_stock=true`, and team-search is stopped and started with docker. See
flows/recsys_stock_flow.py for the private team-ai without the `search:read` scope.
"""

from __future__ import annotations

from typing import Any

from pytest_bdd import given, then, when

from src.api.services.recommendation_service import (
    CONTEXT_CART,
    CONTEXT_HOMEPAGE,
)
from tests.e2e.flows import recsys_stock_flow as rsf
from tests.e2e.support import cart_cross_sell_support as cx
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

STOCK = 5
POPULAR = 4
RESULT_LIMIT = 8


def _st(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("isr", {})


def _publish(world: World, labels: list[str]) -> dict[str, str]:
    for label in labels:
        s.create_listing(world, label, stock=STOCK)
    for label in labels:
        s.wait_indexed(world, label)
        s.wait_stock(world, label, STOCK)
    return {label: s.listing(world, label).id for label in labels}


def _sell_out(world: World, label: str) -> None:
    listed = s.listing(world, label)
    current = s.ok_json(s.post(s.LISTING + "GetListing", {"id": listed.id}))["listing"]
    delta = -int(current.get("stock", 0))
    s.ok_json(
        s.post(
            s.LISTING + "UpdateListing",
            {"listing": current, "stockDelta": delta},
            s.seller_of(world).token,
        )
    )
    s.wait_stock(world, label, 0)


def _cart_payload(world: World) -> dict[str, Any]:
    return {
        "context": CONTEXT_CART,
        "contextListingIds": [_st(world)["ids"]["seed"]],
        "limit": RESULT_LIMIT,
    }


def _ids(answer: dict[str, Any]) -> list[str]:
    return cx.ids_of(answer)


@given(
    "the global popular list holds four published listings of four sellers with stock 5 in search"
)
def isr_popular(world: World) -> None:
    st = _st(world)
    rsf.ensure_serving_generation(world)
    cat = cx.Catalogue(world)
    labels = [f"p{n}" for n in range(POPULAR)]
    ids = _publish(world, labels)
    run = cat.run
    cat.set_popular(
        [
            {
                "listing_id": ids[label],
                "score": 100.0 - n,
                "seller_id": f"isr-{run}-seller-{label}",
                "category_id": f"isr-{run}-cat",
                "visible": True,
            }
            for n, label in enumerate(labels)
        ]
    )
    st.update(cat=cat, ids=ids, popular={ids[label] for label in labels})


@given("Recommend for home_feed returns all four listings")
def isr_home_first(world: World) -> None:
    st = _st(world)
    payload = {"context": CONTEXT_HOMEPAGE, "limit": RESULT_LIMIT}
    answer = cx.recommend_until(
        world,
        payload,
        lambda ids: set(ids) == st["popular"],
        "home_feed over the four published popular listings",
    )
    st.update(payload=payload, first=answer)


@when("the seller sells out one of them through the gateway and search shows its stock as 0")
def isr_sell_out_popular(world: World) -> None:
    st = _st(world)
    _sell_out(world, "p1")
    st["sold_out"] = st["ids"]["p1"]


@when("team-search is stopped")
def isr_stop_search(world: World) -> None:
    world.add_cleanup(lambda: (rsf.start_search(), rsf.wait_search_healthy()))
    rsf.stop_search()


@when("Recommend for home_feed is called again through the gateway")
def isr_home_again(world: World) -> None:
    st = _st(world)
    st["answer"] = cx.recommend(world, st["payload"])


@then(
    "the second response no longer contains that listing, still contains the other three and carries the same model version"
)
def isr_home_after(world: World) -> None:
    st = _st(world)
    ids = _ids(st["answer"])
    assert st["sold_out"] not in ids, f"sold-out listing still served: {ids}"
    assert set(ids) == st["popular"] - {st["sold_out"]}, f"expected the other three, got {ids}"
    assert st["answer"].get("modelVersion") == st["first"].get(
        "modelVersion"
    ), "a training run happened between the two calls"
