"""Offline recsys pipeline: evaluation, model registry and promotion gate.

Black-box: every scenario runs the real platform-recsys job image (`python -m recsys`)
against the stack's Redis and Qdrant, in a per-worker namespace (recsys_job_flow), and
asserts on what the job reports, what it leaves in the stores and what it registers in MLflow.
Nothing is mocked and nothing runs in-process.

The registry is MLflow (recsys-auto-train): the job reads MLFLOW_TRACKING_URI, every scenario
starts from an empty `recsys-*` registry (it is shared by all workers, so these scenarios are
@destructive) and the gate decides from the `recsys-als` policy (+1 % ndcg@10 over the champion,
inclusive). An equal-scoring retrain cannot clear that, which is how a rejected candidate is made
without a lever in the job's environment. A rejected incumbent comparison is also driven by seeding
a champion no candidate can reach.
"""

from __future__ import annotations

import time

import pytest

from src.api.mlflow_registry import MlflowRegistry
from src.api.recsys_job import MLFLOW_IN_STACK
from tests.e2e.flows.recsys_job_flow import JobRun
from tests.e2e.support.world import World

_MLFLOW_ENV = {"MLFLOW_TRACKING_URI": MLFLOW_IN_STACK}
ALS = "recsys-als"


def registry(world: World) -> MlflowRegistry:
    return world.state.extra.setdefault("mlflow_registry", MlflowRegistry())


def newest_als(world: World) -> dict:
    version = registry(world).newest_version(ALS)
    assert version is not None, "recsys-als has no version in MLflow"
    return version


def _events(rows: list[tuple[str, str, str, float]]) -> list[dict]:
    now = time.time()
    return [
        {"user": u, "listing": lid, "event_type": et, "ts": now - hours_ago * 3600}
        for u, lid, et, hours_ago in rows
    ]


def _plan(world: World, events: list[dict], runs: list[dict[str, str]]) -> None:
    # The registry is shared by every worker: start from an empty one (D13 reset).
    try:
        registry(world).reset_registry()
    except Exception as exc:  # noqa: BLE001
        pytest.fail(f"MLflow registry not reachable or not resettable: {exc!r}")
    world.state.extra["recsys_plan"] = (events, [{**_MLFLOW_ENV, **run} for run in runs])


def _runs(world: World) -> list[JobRun]:
    return world.state.extra["recsys_runs"]


# ── Given ─────────────────────────────────────────────────────────────────
# ── When ──────────────────────────────────────────────────────────────────
# ── Then ──────────────────────────────────────────────────────────────────
