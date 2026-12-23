"""Steps for the nearline-CTR scenarios (add-recsys-nearline-signals, wire-debiased-ctr-ranker-features)."""

from __future__ import annotations

from pytest_bdd import then, when

from tests.e2e.support import mla_support as mla
from tests.e2e.support import rss_support as rss
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra.setdefault("mla", {})


@when(
    "two home-feed candidates have equal model scores and only the second has a nearline CTR in Redis"
)
def mla_only_second_has_nearline(world: World) -> None:
    first, second = mla.listing_ids("nl")
    mla.serve_tied_pair(world, first, second)
    mla.put_ctr(world, second, clicks_ips=8.0, imprs_ips=40.0)
    _x(world).update(pair=(first, second), response=mla.await_pair(world, first, second))


@then("a Recommend call through the gateway ranks the second above the first")
def mla_second_above_first(world: World) -> None:
    first, second = _x(world)["pair"]
    got = rss.ids(_x(world)["response"])
    assert got.index(second) < got.index(first), got


@then("with no nearline row for either, the order is the candidates' own order")
def mla_no_nearline_keeps_order(world: World) -> None:
    first, second = _x(world)["pair"]
    mla.remove_ctr(second)
    got = rss.ids(mla.await_pair(world, first, second))
    assert got.index(first) < got.index(second), got
