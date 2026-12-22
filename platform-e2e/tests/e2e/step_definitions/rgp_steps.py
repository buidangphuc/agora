"""Steps for recsys-generation-publish (area rgp-e2e). Every scenario is @destructive.

Black box: the real platform-recsys image runs on governed dataset fixtures that include the
scenario's buyer (recsys_job_flow, live mode: the stack's serving Redis DB 0, Qdrant aliases and the
registry), and recommendations are read through the gateway as that buyer
(RecommendationService/Recommend, `modelVersion`). Redis pointers, generation keys, Qdrant aliases
and collections and the registry come from the job driver's snapshot after each run.

Scenarios rewrite what every other recommendation scenario reads. The binder republishes a real
generation (governed dataset from the stack exports, forced promotion) once, after the module.
"""

from __future__ import annotations

import time

from pytest_bdd import given, then, when

from src.api.mlflow_registry import MlflowRegistry
from src.api.recsys_job import MLFLOW_IN_STACK
from src.api.services.recommendation_service import CONTEXT_HOMEPAGE
from tests.e2e.flows.recsys_job_flow import JobRun, run_recsys_job
from tests.e2e.support.world import World

ITEM_ALIAS = "item_als_vectors"
ALS = "recsys-als"
# The registry is MLflow (recsys-auto-train). The gate is the `recsys-als` policy (+1 % ndcg@10 over
# the champion): `better_b` genuinely scores far above `good_a` and `regressing` is `good_a`'s own
# data again (an equal score cannot clear +1 %), so no forcing lever is needed.
_MLFLOW_ENV = {"MLFLOW_TRACKING_URI": MLFLOW_IN_STACK}
_ORDINAL = {"first": 0, "second": 1, "third": 2}
_FOLLOW_S = 10.0
_SETTLE_S = 20.0  # the 5 s pointer memo plus slack, for scenarios that are not about latency
_POLL_S = 0.5


def _ctx(world: World) -> dict:
    return world.state.extra.setdefault("rgp", {"versions": [], "state": None, "before": None})


def _registry(world: World) -> MlflowRegistry:
    return _ctx(world).setdefault("registry", MlflowRegistry())


def _buyer_id(world: World) -> str:
    user = world.state.current_user
    assert user is not None and user.user_id, "no logged-in buyer to put in the dataset fixtures"
    return user.user_id


def _publish(world: World, runs: list[dict], *, reset: bool) -> list[JobRun]:
    """Run the job live over fixture variants and record what each run left behind."""
    ctx = _ctx(world)
    registry = _registry(world)
    if reset:
        registry.reset_registry()  # forget every generation AND every registered recsys model
    result = run_recsys_job(
        [],
        [{**_MLFLOW_ENV, **run} for run in runs],
        live=True,
        reset=reset,
        buyer_id=_buyer_id(world),
        expect_summary=True,
    )
    for run in result:
        assert run.exit_code == 0, f"the job signalled failure: {run.summary}\n{run.log}"
    if reset:
        ctx["versions"] = []
    for run in result:
        if run.summary["decision"] == "promoted":
            ctx["versions"].append(run.summary["model_version"])
    ctx["state"] = result[-1].state
    ctx["runs"] = result
    return result


def _version(world: World, which: str) -> str:
    versions = _ctx(world)["versions"]
    return versions[_ORDINAL[which]]


def _gateway_version(world: World) -> str:
    data = world.service_factory.recommendation.recommend(context=CONTEXT_HOMEPAGE, limit=10)
    version = data.get("modelVersion", "")
    parts = version.split("/")
    # <generation>/<tier>/<ranker>/<arm>: anything else is not the wire format of the spec
    return parts[0] if len(parts) == 4 else version


def _await_gateway_version(world: World, expected: str, timeout_s: float) -> float:
    """Seconds until the buyer's Recommend through the gateway reports `expected`."""
    start = time.monotonic()
    seen = ""
    while True:
        seen = _gateway_version(world)
        elapsed = time.monotonic() - start
        if seen == expected:
            return elapsed
        assert (
            elapsed < timeout_s
        ), f"gateway Recommend still reports {seen!r} after {elapsed:.1f}s, expected {expected!r}"
        time.sleep(_POLL_S)


# ── Given ─────────────────────────────────────────────────────────────────
@given("a model has been promoted on the good dataset")
@given("only one generation was ever promoted")
def rgp_one_model_promoted(world: World) -> None:
    (run,) = _publish(world, [{"@fixture": "good_a"}], reset=True)
    assert run.state["serving"] == run.summary["model_version"], run.state
    _ctx(world)["before"] = run.state


@given("a model has been promoted on the good dataset and the gateway reports it")
def rgp_one_model_promoted_and_visible(world: World) -> None:
    rgp_one_model_promoted(world)
    # The pointer is memoised by team-ai: let it hold the first model before the next promotion.
    _await_gateway_version(world, _version(world, "first"), _SETTLE_S)


@given("two models have been promoted")
@given("two models were promoted")
def rgp_two_models_promoted(world: World) -> None:
    first, second = _publish(world, [{"@fixture": "good_a"}, {"@fixture": "better_b"}], reset=True)
    assert first.summary["decision"] == second.summary["decision"] == "promoted"
    _ctx(world)["before"] = second.state


# ── When ──────────────────────────────────────────────────────────────────
@when("a new model is promoted")
def rgp_promote_new(world: World) -> None:
    _publish(world, [{"@fixture": "better_b"}], reset=False)
    _ctx(world)["promoted_at"] = time.monotonic()


# ── Then ──────────────────────────────────────────────────────────────────
@then(
    "within 10 seconds the generation segment of a buyer's model_version through the gateway is the new model's version"
)
def rgp_gateway_follows_within_10s(world: World) -> None:
    ctx = _ctx(world)
    new = ctx["versions"][-1]
    assert new != ctx["versions"][0], ctx["versions"]
    # The clock started when the job finished publishing, not when this step began.
    budget = _FOLLOW_S - (time.monotonic() - ctx["promoted_at"])
    _await_gateway_version(world, new, max(budget, _POLL_S))
