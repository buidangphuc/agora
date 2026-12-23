"""Steps for recommendations/recsys_auto_train.feature (change recsys-auto-train, all @destructive).

Black box, from the spec only. The real recsys image runs against the stack's live serving
data (Redis DB 0, default Qdrant collections) and MLflow on :5050 (src/api/recsys_job.py runs it
in a throwaway container on the stack network; src/api/mlflow_registry.py talks MLflow REST).

Determinism (D13): every scenario starts with a reset (delete the `recsys-*` registered models,
forget every generation), then seeds explicitly: registry champions through the library's `seed`,
a prior generation g1 published by the job itself, the dataset snapshot written fresh. Pass and
fail are driven by seeding a weak or a strong champion.

Assertions name "the newest version of recsys-<model>": no generation -> version mapping is assumed.
"""

from __future__ import annotations

import os
import re
import time

from pytest_bdd import given, parsers, then, when

from src.api import rank_signal
from src.api.mlflow_registry import RECSYS_MODELS, STRONG, WEAK, MlflowRegistry
from src.api.recsys_job import (
    RESET,
    compose_chain,
    job_action,
    run_actions,
    serving_state,
)
from src.api.services.recommendation_service import CONTEXT_HOMEPAGE
from tests.e2e.support.pear_edge_support import DC_WRAPPER_DEFAULT
from tests.e2e.support.world import World

_SETTLE_S = 20.0  # ai memoises the serving pointer for ~5 s
_POLL_S = 0.5
_FIXTURE_USER_KEYS = [f"u-{i:04d}" for i in range(1, 51)]


def _ctx(world: World) -> dict:
    return world.state.extra.setdefault("rat", {})


def _registry(world: World) -> MlflowRegistry:
    ctx = _ctx(world)
    if "registry" not in ctx:
        ctx["registry"] = MlflowRegistry()
    return ctx["registry"]


def _buyer_id(world: World) -> str:
    user = world.state.current_user
    return user.user_id if user is not None and user.user_id else ""


def _recommend(world: World) -> dict:
    return world.service_factory.recommendation.recommend(context=CONTEXT_HOMEPAGE, limit=10)


# ── Given: reset and explicit seeding ─────────────────────────────────────
@given("the recsys serving state and the recsys registry are reset")
def reset_everything(world: World) -> None:
    ctx = _ctx(world)
    ctx["t0_ms"] = int(time.time() * 1000)
    run_actions([RESET])
    _registry(world).reset_registry()
    state = serving_state()
    assert state["serving"] is None and state["previous"] is None, state
    assert not state["generations"] and not state["collections"], state


@given(parsers.parse('a {kind} champion is seeded for "{model}"'))
def seed_champion(world: World, kind: str, model: str) -> None:
    metrics = {"weak": WEAK, "strong": STRONG}[kind][model]
    registry = _registry(world)
    registry.seed(model, metrics)
    champion = registry.alias(model, "champion")
    assert champion is not None, f"seeding {model} left no champion alias"
    _ctx(world).setdefault("seeded", {})[model] = champion


@given("weak champions are seeded for recsys-als, recsys-gbdt and recsys-two-tower")
def seed_three_weak(world: World) -> None:
    for model in RECSYS_MODELS:
        seed_champion(world, "weak", model)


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


@given("a dataset of fifty users keyed u-0001 to u-0050")
def keyed_dataset(world: World) -> None:
    _ctx(world)["dataset"] = "keyed"


# ── When ──────────────────────────────────────────────────────────────────
def _run_job(world: World, **kwargs) -> None:
    ctx = _ctx(world)
    registry = _registry(world)
    ctx["counts_before"] = registry.version_counts() if registry.healthy() else None
    ctx.setdefault("before", serving_state())
    dataset = ctx.get("dataset", "better_b")
    age = ctx.get("age_hours", 0)
    (ctx["result"],) = run_actions(
        [job_action(dataset, age_hours=age, **kwargs)], buyer_id=_buyer_id(world)
    )


@when("the recsys job runs on a new dataset")
@when("the recsys job runs")
def run_job(world: World) -> None:
    _run_job(world)


@when("the featurestore materialize and dataset jobs and then the recsys compose job run")
def run_compose_chain(world: World) -> None:
    ctx = _ctx(world)
    wrapper = os.getenv("DC_WRAPPER", DC_WRAPPER_DEFAULT)
    ctx["chain"] = compose_chain(wrapper)


# ── Then: the job ─────────────────────────────────────────────────────────
@then(parsers.parse("the job exits with code {code:d}"))
def exit_code_is(world: World, code: int) -> None:
    run = _ctx(world)["result"]
    assert run.exit_code == code, f"exit {run.exit_code}, expected {code}:\n{run.log[-2500:]}"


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


@then(parsers.parse('the newest version of "{model}" is tagged "{tag}" "{value}"'))
def newest_tagged(world: World, model: str, tag: str, value: str) -> None:
    version = _newest(world, model)
    if value in ("promoted", "rejected"):
        # a version the job created, not the seeded champion that was there before the run
        seeded = _ctx(world).get("seeded", {}).get(model)
        assert int(version["version"]) != seeded, (
            f"the job registered no new version of {model}: the newest one (v{seeded}) is the "
            "seeded champion"
        )
    tags = _registry(world).tags(version)
    assert tags.get(tag) == value, f"{model} v{version['version']} tags: {tags}"


@then("each of recsys-als, recsys-gbdt and recsys-two-tower has a new version with a gate decision")
def three_decided(world: World) -> None:
    seeded = _ctx(world).get("seeded", {})
    for model in RECSYS_MODELS:
        version = _newest(world, model)
        assert int(version["version"]) != seeded.get(model), f"the job registered no new version of {model}"
        tags = _registry(world).tags(version)
        assert tags.get("gate.outcome") in ("promoted", "rejected"), f"{model} v{version['version']} tags: {tags}"


# ── Then: serving ─────────────────────────────────────────────────────────
# ── PII scan (RAT-25, RAT-49) ─────────────────────────────────────────────
@then(
    "a scan of every run's params, metrics, tags, run name and artifacts, of the registry's model and version tags and descriptions and of the job's stdout finds no fixture user key"
)
def scan_finds_nothing(world: World) -> None:
    registry = _registry(world)
    run_ids = [
        v["run_id"] for model in registry.registered_models() for v in registry.versions(model)
    ]
    run_ids += registry.run_ids_since(_ctx(world)["t0_ms"])
    report = registry.scan_runs(run_ids, _FIXTURE_USER_KEYS)
    registry.scan_registry(_FIXTURE_USER_KEYS, report)
    run = _ctx(world).get("result")
    if run is not None:
        registry.scan_text(report, "job_stdout", "job stdout", run.log, _FIXTURE_USER_KEYS)
    # The scan must have looked at the job's runs (params/metrics/tags, real artifact files), the
    # registered models and their versions, and the job's output.
    assert report.runs >= 2, f"the scan only covered {report.runs} run(s)"
    assert report.artifact_files >= 1, "the scan found no artifact file to read"
    assert report.registry_objects >= 2, "the scan found no registered model version to read"
    assert report.text_sources >= 1, "the job's stdout was not scanned"
    assert not report.hits, f"user keys found in MLflow: {report.hits[:10]}"
    _ctx(world)["scan"] = report


@then("no artifact is named like user factors")
def no_user_factor_artifact(world: World) -> None:
    paths = _ctx(world)["scan"].artifact_paths
    bad = [p for p in paths if re.search(r"user", p, re.I)]
    assert not bad, f"artifacts named like user data: {bad}"


@given(parsers.parse('a scratch MLflow run with "{key}" logged as a param and as artifact text'))
def scratch_run(world: World, key: str) -> None:
    registry = _registry(world)
    run_id = registry.create_scratch_run()
    world.add_cleanup(lambda: registry.delete_run(run_id))
    registry.log_param(run_id, "note", key)
    registry.log_artifact_text(run_id, "note.txt", f"planted {key} here")
    _ctx(world)["scratch"] = run_id


@given(parsers.parse('a scratch registered model version with "{key}" in a version tag'))
def scratch_version_tag(world: World, key: str) -> None:
    registry = _registry(world)
    name = "recsys-e2e-pii-control"
    world.add_cleanup(lambda: registry.delete_model(name))
    registry.create_scratch_version_with_tag(name, "gate.reason", f"planted {key}")
    _ctx(world)["scratch_model"] = name


@when("the PII scan runs on that run for the fixture user keys")
def scan_scratch(world: World) -> None:
    ctx = _ctx(world)
    registry = _registry(world)
    ctx["scratch_report"] = registry.scan_runs([ctx["scratch"]], _FIXTURE_USER_KEYS)
    if "scratch_model" in ctx:
        registry.scan_registry(_FIXTURE_USER_KEYS, ctx["scratch_report"], [ctx["scratch_model"]])


@then(parsers.parse('the scan reports "{key}" in a model version tag'))
def scan_reports_version_tag(world: World, key: str) -> None:
    hits = _ctx(world)["scratch_report"].hits
    assert any(h.where == "version_tag" and h.key == key for h in hits), f"no tag hit: {hits}"


@then(parsers.parse('the scan reports "{key}" in a param and in an artifact'))
def scan_reports_planted(world: World, key: str) -> None:
    hits = _ctx(world)["scratch_report"].hits
    wheres = {h.where for h in hits if h.key == key}
    assert "param" in wheres, f"no param hit for {key}: {hits}"
    assert "artifact_content" in wheres, f"no artifact hit for {key}: {hits}"
