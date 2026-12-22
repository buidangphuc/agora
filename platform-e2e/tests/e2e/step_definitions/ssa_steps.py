"""Steps for serving-switch-atomicity (area ssa-e2e).

Black box: the real platform-recsys image publishes generations (same driver as
recsys-generation-publish), similar items are read through the gateway as a logged-in buyer, and the
serving pointer / aliases are read and written in the stack's real Redis and Qdrant (host-published
ports). Each generation's item collection gets a marker point (listing id ``ssa-marker-<version>``)
carrying the seed listing's own vector, so it is the nearest neighbour and names the collection a
Recommend answer was read from. Pointer and alias edits simulate the states a crashed or lagging
publish leaves; the module teardown republishes a real generation through the production path.
"""

from __future__ import annotations

import os
import time
import uuid

import httpx
from pytest_bdd import given, then, when

from src.api.services.recommendation_service import CONTEXT_SIMILAR_ITEMS
from tests.e2e.flows.recsys_stock_flow import seed_stock
from tests.e2e.step_definitions.rgp_steps import (
    _ctx,
    _publish,
    _version,
)
from tests.e2e.support.world import World

QDRANT_URL = os.getenv("QDRANT_URL", "http://localhost:6333")
ITEM_ALIAS = "item_als_vectors"
SEED = "rgp-item-0-0"  # in every fixture dataset of the job driver
# Must equal platform-recsys recsys/load/qdrant.py `_NS` (point id = uuid5(NS, listing id)).
_NS = uuid.UUID("6f7a1e2c-9b3d-4c5a-8e21-0d9f4a2b1c00")
_SETTLE_S = 20.0  # the 5 s pointer memo plus slack
_POLL_S = 0.5


def ssa_point_id(source_id: str) -> str:
    return str(uuid.uuid5(_NS, source_id))


def ssa_marker(version: str) -> str:
    return f"ssa-marker-{version}"


def ssa_item_collection(version: str) -> str:
    return f"{ITEM_ALIAS}__{version}"


def ssa_qdrant(method: str, path: str, body: dict | None = None) -> dict:
    resp = httpx.request(method, f"{QDRANT_URL}{path}", json=body, timeout=30.0)
    assert resp.status_code < 300, f"qdrant {method} {path} -> {resp.status_code}: {resp.text}"
    return resp.json()


def ssa_add_marker(version: str) -> None:
    """A point in the generation's item collection with the seed listing's own vector."""
    collection = ssa_item_collection(version)
    got = ssa_qdrant(
        "POST",
        f"/collections/{collection}/points",
        {"ids": [ssa_point_id(SEED)], "with_vector": True, "with_payload": False},
    )["result"]
    assert got, f"seed {SEED} is not in {collection}"
    ssa_qdrant(
        "PUT",
        f"/collections/{collection}/points?wait=true",
        {
            "points": [
                {
                    "id": ssa_point_id(ssa_marker(version)),
                    "vector": got[0]["vector"],
                    "payload": {
                        "listing_id": ssa_marker(version),
                        "model_version": version,
                        "visible": True,
                    },
                }
            ]
        },
    )


def ssa_similar_ids(world: World) -> list[str]:
    data = world.service_factory.recommendation.recommend(
        context=CONTEXT_SIMILAR_ITEMS, seed_listing_id=SEED, limit=10
    )
    items = sorted(data.get("items") or [], key=lambda it: it.get("rank", 0))
    return [it.get("listingId", "") for it in items]


def ssa_await_marker(world: World, expected: str, others: list[str]) -> None:
    """Poll similar items until the expected generation's marker is served; the other generations'
    markers must be absent from that answer."""
    deadline = time.monotonic() + _SETTLE_S
    seen: list[str] = []
    while True:
        seen = ssa_similar_ids(world)
        if ssa_marker(expected) in seen:
            break
        assert time.monotonic() < deadline, (
            f"similar items never contained {ssa_marker(expected)} within {_SETTLE_S:.0f}s; "
            f"last answer: {seen}"
        )
        time.sleep(_POLL_S)
    present = [o for o in others if ssa_marker(o) in seen]
    assert not present, f"answer mixed generations: {seen} (unexpected markers of {present})"


# ── Given ─────────────────────────────────────────────────────────────────
@given("two models have been promoted")
def ssa_two_models(world: World) -> None:
    first, second = _publish(world, [{"@fixture": "good_a"}, {"@fixture": "better_b"}], reset=True)
    assert first.summary["decision"] == second.summary["decision"] == "promoted"
    _ctx(world)["before"] = second.state


@given("each generation's item collection holds a marker next to the seed listing")
def ssa_markers(world: World) -> None:
    versions = [_version(world, which) for which in ("first", "second")]
    seed_stock(world, [ssa_marker(v) for v in versions])
    for version in versions:
        ssa_add_marker(version)


# ── When ──────────────────────────────────────────────────────────────────
@when("the buyer opens similar items for the seed listing")
def ssa_open_similar(world: World) -> None:
    _ctx(world)[
        "ssa_answer"
    ] = None  # the Then step polls the gateway until the pointer memo settles


# ── Then ──────────────────────────────────────────────────────────────────
@then("the answer is read from the second model's collection")
def ssa_answer_second(world: World) -> None:
    ssa_await_marker(world, _version(world, "second"), [_version(world, "first")])
