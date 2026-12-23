"""Steps for the ML recsys changes (area mlr). Black box: the real recsys job image (mlr_job_flow) and,
for the nearline scenarios, beacons posted through the gateway edge.

Every scenario runs in the worker's own Redis DB / Qdrant namespace; nothing touches serving data.
"""

from __future__ import annotations

import time
import uuid

from pytest_bdd import then, when

from src.constants import gateway_endpoints as ep
from tests.e2e.flows.mlr_job_flow import run_plan
from tests.e2e.support.world import World

FEATURES = ("weight", "user_items", "item_users", "top_score")
TWO_TOWER = {"ENABLE_TWO_TOWER": "true"}


def _ctx(world: World) -> dict:
    return world.state.extra.setdefault("mlr", {})


def _steps(world: World, steps: list[dict]) -> list[dict]:
    results = run_plan(steps)
    _ctx(world)["results"] = results
    return results


def _results(world: World) -> list[dict]:
    return _ctx(world)["results"]


def _beacon(world: World, event_type: str, listing: str, session: str, category: str) -> None:
    body = {
        "type": event_type,
        "listingId": listing,
        "sessionId": session,
        "itemCategory": category,
        "path": f"/listing/{listing}",
    }
    # personalisation consent (p=1): the nearline layer drops events without it
    consent = f"agora_consent=v=1&a=1&m=0&p=1&ts={int(time.time())}"
    resp = world.service_factory.tracking.send(
        "POST", ep.TRACK, json_body=body, extra_headers={"Cookie": consent}
    )
    assert resp.status_code == 202, f"beacon refused: {resp.status_code} {resp.text}"


def _user_id(world: World) -> str:
    user = world.state.current_user
    assert user is not None and user.user_id, "no logged-in buyer"
    return user.user_id


# ── nearline ────────────────────────────────────────────────────────────────
@when("the buyer views two listings in one session and the nearline consumer drains the topic")
def view_two_then_drain(world: World) -> None:
    tag = uuid.uuid4().hex[:10]
    ctx = _ctx(world)
    ctx.update(
        a=f"mlr-{tag}-a", b=f"mlr-{tag}-b", cat_a=f"mlr-cat-{tag}-a", cat_b=f"mlr-cat-{tag}-b",
        user=_user_id(world),
    )  # fmt: skip
    session = f"mlr-sess-{tag}"
    _beacon(world, "view", ctx["a"], session, ctx["cat_a"])
    _beacon(world, "view", ctx["b"], session, ctx["cat_b"])
    (result,) = _steps(world, [{"op": "nearline"}])
    assert result["exit_code"] == 0, result["log_tail"]


@then(
    "the nearline layer records the second listing then the first in the buyer's recent items list in Redis"
)
def recents_in_redis(world: World) -> None:
    ctx = _ctx(world)
    entry = _results(world)[0]["nearline"][f"recs:nearline:user:{ctx['user']}:items"]
    assert [m for m, _ in entry["members"]][:2] == [ctx["b"], ctx["a"]], entry
    assert entry["ttl"] > 0


@then("the category affinities of both listings are incremented")
def category_affinities(world: World) -> None:
    ctx = _ctx(world)
    fields = _results(world)[0]["nearline"][f"recs:nearline:user:{ctx['user']}:cats"]["fields"]
    assert float(fields[ctx["cat_a"]]) >= 1.0 and float(fields[ctx["cat_b"]]) >= 1.0, fields


# ── drift ───────────────────────────────────────────────────────────────────
# ── two-tower ───────────────────────────────────────────────────────────────
