"""Steps for recommendations/recsys_auto_train.feature (change recsys-auto-train, all @destructive).

Black box, from the spec only. The real recsys image runs against the stack's live serving
data (Redis DB 0, default Qdrant collections) and MLflow on :5050 (src/api/recsys_job.py runs it
in a throwaway container on the stack network; src/api/mlflow_registry.py talks MLflow REST).

Determinism (D13): every scenario starts with a reset (delete the `recsys-*` registered models,
forget every generation), then seeds weak registry champions through the library's `seed`.

Assertions name "the newest version of recsys-<model>": no generation -> version mapping is assumed.
"""

from __future__ import annotations

import os

from pytest_bdd import given, then, when

from src.api import rank_signal
from src.api.mlflow_registry import RECSYS_MODELS, WEAK, MlflowRegistry
from src.api.recsys_job import (
    compose_chain,
    reset_serving,
    serving_state,
)
from tests.e2e.support.pear_edge_support import DC_WRAPPER_DEFAULT
from tests.e2e.support.world import World


def _ctx(world: World) -> dict:
    return world.state.extra.setdefault("rat", {})


def _registry(world: World) -> MlflowRegistry:
    ctx = _ctx(world)
    if "registry" not in ctx:
        ctx["registry"] = MlflowRegistry()
    return ctx["registry"]


# ── Given: reset and explicit seeding ─────────────────────────────────────
@given("the recsys serving state and the recsys registry are reset")
def reset_everything(world: World) -> None:
    reset_serving()
    _registry(world).reset_registry()
    state = serving_state()
    assert state["serving"] is None and state["previous"] is None, state
    assert not state["generations"] and not state["collections"], state


@given("weak champions are seeded for recsys-als, recsys-gbdt and recsys-two-tower")
def seed_three_weak(world: World) -> None:
    for model in RECSYS_MODELS:
        registry = _registry(world)
        registry.seed(model, WEAK[model])
        champion = registry.alias(model, "champion")
        assert champion is not None, f"seeding {model} left no champion alias"
        _ctx(world).setdefault("seeded", {})[model] = champion


@given("the stack's ranking events are seeded so that clicks depend on item price")
def seed_price_dependent_ranking_events(world: World) -> None:
    """D13 fixture: the chain reads real events, so the events carry a signal the trainer can learn.

    The listings are posted and viewed first, then a feature snapshot is taken (impressions are joined to the snapshot before them), then
    impression lists whose clicks depend on price are posted through the gateway and the step waits
    until the analytics Parquet export, which the featurestore reads, holds them. The events are
    tagged with the impression id prefix `rat34-`; the event log is append-only.
    """
    listings = rank_signal.post_listings()
    rank_signal.materialize_now(os.getenv("DC_WRAPPER", DC_WRAPPER_DEFAULT))
    already = rank_signal.exported_count()
    posted = rank_signal.seed_price_dependent_events(listings)
    rank_signal.wait_exported(already + posted)


# ── When ──────────────────────────────────────────────────────────────────
@when("the featurestore materialize and dataset jobs and then the recsys compose job run")
def run_compose_chain(world: World) -> None:
    ctx = _ctx(world)
    wrapper = os.getenv("DC_WRAPPER", DC_WRAPPER_DEFAULT)
    ctx["chain"] = compose_chain(wrapper)


# ── Then: the job ─────────────────────────────────────────────────────────
@then("every job of the chain succeeds")
def chain_succeeds(world: World) -> None:
    chain = _ctx(world)["chain"]
    for step in chain:
        assert step.succeeded, f"{step.step} exited {step.exit_code}:\n{step.output[-3000:]}"
    assert [s.step for s in chain] == [
        "featurestore@early",
        "featurestore",
        "featurestore-dataset",
        "recsys",
    ], chain


# ── Then: the registry ────────────────────────────────────────────────────
def _newest(world: World, model: str) -> dict:
    version = _registry(world).newest_version(model)
    assert version is not None, f"{model} has no version in MLflow"
    return version


@then("each of recsys-als, recsys-gbdt and recsys-two-tower has a new version with a gate decision")
def three_decided(world: World) -> None:
    seeded = _ctx(world).get("seeded", {})
    for model in RECSYS_MODELS:
        version = _newest(world, model)
        assert int(version["version"]) != seeded.get(
            model
        ), f"the job registered no new version of {model}"
        tags = _registry(world).tags(version)
        assert tags.get("gate.outcome") in (
            "promoted",
            "rejected",
        ), f"{model} v{version['version']} tags: {tags}"
