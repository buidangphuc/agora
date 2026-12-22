"""Steps for search/search_read_model_deletes.feature (change port-search-read-model-correctness)."""

from __future__ import annotations

import json

from pytest_bdd import given, then, when

from tests.e2e.flows.oic_inv_flow import register
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

VICTIM = "victim"
OTHER = "other"


# ── givens ───────────────────────────────────────────────────────────────
@given(
    "a seller with two published listings that a seller_id search counts as total 2 and a sellers facet of 2"
)
def seller_with_two(world: World) -> None:
    seller = s.seller_of(world)
    s.create_listing(world, VICTIM, stock=5)
    s.create_listing(world, OTHER, stock=5)
    sid = s.subject(seller.token)

    def two() -> bool:
        body = s.ok_json(s.search("", filters={"seller_id": sid}))
        sellers = {
            b["key"]: int(b.get("count", 0)) for b in body.get("facets", {}).get("sellers", [])
        }
        return s.total_of(s.search("", filters={"seller_id": sid})) == 2 and sellers.get(sid) == 2

    s.eventually(two, "the seller_id search to count 2 listings and a sellers facet of 2", 90.0)


# ── whens ────────────────────────────────────────────────────────────────
@when("the seller deletes one of them through the gateway")
def delete_one_of_two(world: World) -> None:
    s.delete_and_wait_consumed(world, VICTIM)


# ── thens ────────────────────────────────────────────────────────────────
@then(
    "within 30 seconds the same search returns total 1, only the remaining listing and a "
    "sellers facet of 1, and a saved search with that filter run by a buyer returns only the "
    "remaining listing"
)
def totals_and_facets_after_delete(world: World) -> None:
    sid = s.subject(s.seller_of(world).token)
    remaining = s.listing(world, OTHER).id
    gone = s.listing(world, VICTIM).id

    def settled() -> bool:
        resp = s.search("", filters={"seller_id": sid})
        body = s.ok_json(resp)
        sellers = {
            b["key"]: int(b.get("count", 0)) for b in body.get("facets", {}).get("sellers", [])
        }
        return s.hit_ids(resp) == [remaining] and s.total_of(resp) == 1 and sellers.get(sid) == 1

    s.eventually(settled, "total 1, one hit and a sellers facet of 1 after the delete")
    buyer = register(world, "buyer")
    saved = s.ok_json(s.save_search(buyer.token, "", json.dumps({"seller_id": sid})))
    run = s.run_saved(buyer.token, saved["savedSearch"]["id"])
    ids = s.hit_ids(run)
    assert gone not in ids and remaining in ids, f"saved search returned {ids}: {run.text}"
