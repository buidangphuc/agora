"""Steps for recs-experiment-arms (area era-e2e), through the gateway and the stack's Flipt.

The flag is seeded with ai's seed script and driven over Flipt's REST API; teardown always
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
@when("anonymous visitors request homepage recommendations until both variants are assigned")
def era_until_both_arms(world: World) -> None:
    by_arm: dict[str, dict[str, Any]] = {}
    deadline = time.monotonic() + ROLLOUT_SETTLE_S
    while time.monotonic() < deadline and not {ARM_CONTROL, ARM_SIMILARITY} <= by_arm.keys():
        response = anonymous_recommend(f"e2e-era-{uuid.uuid4().hex}")
        by_arm[segments(response)[3]] = response
    _x(world)["by_arm"] = by_arm


@then(parsers.parse('the responses contain both arm "{control}" and arm "{similarity}"'))
def era_both_arms(world: World, control: str, similarity: str) -> None:
    arms = _x(world)["by_arm"].keys()
    assert {control, similarity} <= arms, arms


@then(parsers.parse('the ranker segment of the similarity response is "{ranker}"'))
def era_ranker_is(world: World, ranker: str) -> None:
    response = _x(world)["by_arm"][ARM_SIMILARITY]
    assert segments(response)[2] == ranker, response


@then("the tier segment of the similarity response is one the default ladder produces")
def era_tier_in_ladder(world: World) -> None:
    response = _x(world)["by_arm"][ARM_SIMILARITY]
    assert segments(response)[1] in LADDER_TIERS, response
