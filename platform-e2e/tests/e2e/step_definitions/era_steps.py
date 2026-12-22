"""Steps for recs-experiment-arms (area era-e2e), through the gateway and the stack's Flipt.

The flag is seeded with team-ai's seed script and driven over Flipt's REST API; teardown always
leaves it deleted and re-seeded (disabled, no rules) and Flipt running.
"""

from __future__ import annotations

import time
import uuid
from typing import Any

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services.recommendation_service import CONTEXT_HOMEPAGE
from src.constants import gateway_endpoints as ep
from tests.e2e.flows import flipt_flow as ff
from tests.e2e.flows import recsys_stock_flow as rsf
from tests.e2e.support import rss_support as rss
from tests.e2e.support import srm_support as srm
from tests.e2e.support.world import World

FLAG = ff.EXPERIMENT_FLAG
ARM_CONTROL = f"{FLAG}:control"
ARM_SIMILARITY = f"{FLAG}:similarity"
LADDER_TIERS = {
    "user_precomputed",
    "seed_vector_similarity",
    "popular",
    "global_popular",
    "user_vector",
}
ROLLOUT_SETTLE_S = 20.0


def _x(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("era", {})


def segments(response: dict[str, Any]) -> tuple[str, str, str, str]:
    version = response.get("modelVersion", "")
    parts = version.split("/")
    assert len(parts) == 4, f"model_version {version!r} is not <generation>/<tier>/<ranker>/<arm>"
    return parts[0], parts[1], parts[2], parts[3]


def anonymous_recommend(anon: str) -> dict[str, Any]:
    resp = httpx.post(
        get_settings().gateway_url.rstrip("/") + ep.RECOMMENDATION_RECOMMEND,
        json={"anonymousId": anon, "context": CONTEXT_HOMEPAGE, "limit": 10},
        headers={"Content-Type": "application/json"},
        timeout=15.0,
    )
    resp.raise_for_status()
    return resp.json()


def _ensure_generation(world: World) -> None:
    user = world.state.current_user
    buyer_id = user.user_id if user is not None and user.user_id else srm.buyer_of(world).id
    rsf.ensure_serving_generation(world, buyer_id)


def _seed_flag(world: World) -> None:
    _ensure_generation(world)
    world.add_cleanup(ff.restore_experiment_flag_disabled)
    seeded = ff.run_seed_script()
    assert seeded.returncode == 0, f"seed script failed: {seeded.stdout}{seeded.stderr}"
    assert ff.get_flag() is not None, "seed script did not create the flag"


# ── Flag state ───────────────────────────────────────────────────────────
@given("the experiment flag is enabled with a 50/50 split")
def era_flag_enabled(world: World) -> None:
    _seed_flag(world)
    ff.set_even_rollout()
    ff.set_flag_enabled(True)


# ── Assignment ───────────────────────────────────────────────────────────
@when("one anonymous visitor requests homepage recommendations 5 times through the gateway")
def era_five_calls(world: World) -> None:
    anon = f"e2e-era-{uuid.uuid4().hex}"
    first = _await_assigned(anon)
    _x(world)["responses"] = [first] + [anonymous_recommend(anon) for _ in range(4)]


def _await_assigned(anon: str) -> dict[str, Any]:
    deadline = time.monotonic() + ROLLOUT_SETTLE_S
    last: dict[str, Any] = {}
    while time.monotonic() < deadline:
        last = anonymous_recommend(anon)
        if segments(last)[3] in (ARM_CONTROL, ARM_SIMILARITY):
            return last
        time.sleep(rss.POLL_S)
    raise AssertionError(f"visitor never got an arm of {FLAG}; last {last.get('modelVersion')!r}")


@then("all 5 responses carry the same arm segment, control or similarity of recs-home-feed-ranker")
def era_same_arm(world: World) -> None:
    arms = {segments(r)[3] for r in _x(world)["responses"]}
    assert len(arms) == 1 and arms <= {ARM_CONTROL, ARM_SIMILARITY}, arms


@when("40 distinct anonymous visitors request homepage recommendations")
def era_forty_visitors(world: World) -> None:
    _await_assigned(f"e2e-era-{uuid.uuid4().hex}")
    _x(world)["responses"] = [anonymous_recommend(f"e2e-era-{uuid.uuid4().hex}") for _ in range(40)]


@then(parsers.parse('the responses contain both arm "{control}" and arm "{similarity}"'))
def era_both_arms(world: World, control: str, similarity: str) -> None:
    arms = {segments(r)[3] for r in _x(world)["responses"]}
    assert {control, similarity} <= arms, arms


@when("visitors are requested until one is assigned the similarity variant")
def era_until_similarity(world: World) -> None:
    deadline = time.monotonic() + ROLLOUT_SETTLE_S
    while time.monotonic() < deadline:
        response = anonymous_recommend(f"e2e-era-{uuid.uuid4().hex}")
        if segments(response)[3] == ARM_SIMILARITY:
            _x(world)["response"] = response
            return
    raise AssertionError("no visitor was assigned the similarity variant")


@then(parsers.parse('the ranker segment of that response is "{ranker}"'))
def era_ranker_is(world: World, ranker: str) -> None:
    assert segments(_x(world)["response"])[2] == ranker, _x(world)["response"]


@then("the tier segment of that response is one the default ladder produces")
def era_tier_in_ladder(world: World) -> None:
    assert segments(_x(world)["response"])[1] in LADDER_TIERS, _x(world)["response"]


# ── Flipt down ───────────────────────────────────────────────────────────
# ── Seeding ──────────────────────────────────────────────────────────────
# ── model_version shape ──────────────────────────────────────────────────
# ── Served log line ──────────────────────────────────────────────────────
