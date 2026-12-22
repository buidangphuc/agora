"""The order of the batch phases on every way a run can end (needs PySpark and a JVM)."""

from __future__ import annotations

import logging

import pytest

pytest.importorskip("pyspark")

from recsys import pipeline  # noqa: E402
from tests.dataset_fixture import write_dataset  # noqa: E402
from tests.fakes import FakeQdrantClient, FakeRedis  # noqa: E402
from tests.pipeline_fixture import (  # noqa: E402
    ALS,
    GBDT,
    TWO_TOWER,
    als_rows,
    requires_spark,
    seed_strong,
    seed_weak,
    settings,
    three_model_world,
)

pytestmark = requires_spark

RESOLVE = ["model_version", "attributes", "dataset"]
STAGE_INPUTS = ["two_tower_inputs", "ranker_inputs"]
TRAIN = ["preflight", "spark", "train", "drift", "structural"]
REGISTER = ["evaluate_generation", "start_run", "log_drift", "write_sketches", "evaluate"]
STOPPED_AFTER_ERROR = ["spark_stop", "refresh_ttl"]

BASE_KEYS = [
    "model_version",
    "dataset",
    "decision",
    "reason",
    "metrics",
    "drift",
    "items",
    "users",
    "popular",
]
STRUCTURAL_KEYS = [
    "model_version", "dataset", "decision", "reason", "gate", "drift", "items", "users", "popular",
]  # fmt: skip
PUBLISHED_KEYS = ["qdrant", "cache", "serving", "previous"]


def _record(monkeypatch, tape: list[str], owner, name: str, label: str, detail=None) -> None:
    real = getattr(owner, name)

    def wrapper(*args, **kwargs):
        tape.append(label if detail is None else f"{label} {detail(args)}")
        return real(*args, **kwargs)

    monkeypatch.setattr(owner, name, wrapper)


@pytest.fixture
def tape(monkeypatch) -> list[str]:
    calls: list[str] = []
    rc = pipeline.rc
    for owner, name, label in [
        (pipeline, "resolve_model_version", "model_version"),
        (pipeline.attributes_load, "load_attributes", "attributes"),
        (pipeline, "resolve_dataset", "dataset"),
        (pipeline.two_tower_stage, "resolve_inputs", "two_tower_inputs"),
        (pipeline.ranker_stage, "resolve_inputs", "ranker_inputs"),
        (rc, "preflight", "preflight"),
        (pipeline, "assess_drift", "drift"),
        (pipeline, "structural_check", "structural"),
        (pipeline, "evaluate_generation", "evaluate_generation"),
        (rc, "log_drift", "log_drift"),
        (rc, "write_drift_sketches", "write_sketches"),
        (pipeline.ranker_stage, "run_stage", "gbdt"),
        (pipeline.two_tower_stage, "run_stage", "two_tower"),
        (pipeline, "publish_generation", "publish"),
        (pipeline, "refresh_serving_ttl", "refresh_ttl"),
    ]:
        _record(monkeypatch, calls, owner, name, label)
    _record(monkeypatch, calls, rc, "apply", "apply", lambda a: a[0])
    _record(monkeypatch, calls, rc, "mark_rejected", "mark_rejected", lambda a: f"{a[0]}: {a[2]}")

    for name, label, model in [
        ("start_run", "start_run", None),
        ("evaluate", "evaluate", ALS),
        ("register_rejected", "register_rejected", ALS),
    ]:
        real = getattr(rc, name)

        def wrapper(first, *args, _real=real, _label=label, _model=model, **kwargs):
            if first == _model or (_model is None and str(first).startswith(ALS)):
                calls.append(_label)
            return _real(first, *args, **kwargs)

        monkeypatch.setattr(rc, name, wrapper)

    real_train = pipeline.train_als

    def train(*args, **kwargs):
        if "evaluate_generation" not in calls:
            calls.append("train")
        return real_train(*args, **kwargs)

    monkeypatch.setattr(pipeline, "train_als", train)

    real_build = pipeline.spark_session.build_spark

    def build(cfg):
        calls.append("spark")
        spark = real_build(cfg)
        real_stop = spark.stop

        def stop():
            calls.append("spark_stop")
            real_stop()

        spark.stop = stop
        return spark

    monkeypatch.setattr(pipeline.spark_session, "build_spark", build)
    return calls


def _als_cfg(root, reg, **kw):
    write_dataset(root, als_rows())
    return settings(root, "g1", reg, **kw)


def _three_model_cfg(root, reg, monkeypatch):
    world = three_model_world(root, monkeypatch)
    data = world.pop("dataset_dir")
    return settings(
        data, "g1", reg, enable_gbdt=True, enable_two_tower=True, gbdt_trees=20,
        gbdt_ctr_min_impressions=10**6, two_tower_dim=8, **world,
    )  # fmt: skip


def _run(cfg):
    return pipeline.run(cfg, redis_client=FakeRedis(), qdrant_client=FakeQdrantClient())


def _boom(tape: list[str], label: str):
    def fail(*_a, **_k):
        tape.append(label)
        raise RuntimeError("exploded")

    return fail


def test_a_promoted_run_with_every_stage(tmp_path, reg, monkeypatch, tape):
    cfg = _three_model_cfg(tmp_path, reg, monkeypatch)
    seed_weak(reg, ALS, GBDT, TWO_TOWER)

    summary = _run(cfg)

    assert tape == [
        *RESOLVE, *STAGE_INPUTS, *TRAIN, *REGISTER, "gbdt", "two_tower", "publish",
        f"apply {ALS}", f"apply {GBDT}", f"apply {TWO_TOWER}", "spark_stop",
    ]  # fmt: skip
    assert list(summary) == [*BASE_KEYS, "gbdt", "two_tower", *PUBLISHED_KEYS, "two_tower_items"]
    assert [summary[k]["decision"] for k in ("gbdt", "two_tower")] == ["promoted", "promoted"]


def test_a_promoted_run_without_the_optional_stages(tmp_path, reg, tape):
    summary = _run(_als_cfg(tmp_path, reg))

    assert tape == [*RESOLVE, *TRAIN, *REGISTER, "publish", f"apply {ALS}", "spark_stop"]
    assert list(summary) == [*BASE_KEYS, *PUBLISHED_KEYS]
    assert summary["decision"] == "promoted"


def test_a_structurally_rejected_run(tmp_path, reg, monkeypatch, tape):
    cfg = _als_cfg(tmp_path, reg, enable_gbdt=False)

    def degenerate(*_a, **_k):
        tape.append("structural")
        return False, "degenerate candidate"

    monkeypatch.setattr(pipeline, "structural_check", degenerate)

    summary = _run(cfg)

    assert tape == [
        *RESOLVE, *TRAIN, "start_run", "log_drift", "register_rejected", "refresh_ttl", "spark_stop",
    ]  # fmt: skip
    assert list(summary) == STRUCTURAL_KEYS
    assert (summary["decision"], summary["gate"], summary["reason"]) == (
        "rejected", "structural", "degenerate candidate",
    )  # fmt: skip


def test_a_run_without_a_usable_holdout(tmp_path, reg, monkeypatch, tape):
    cfg = _als_cfg(tmp_path, reg)

    def no_holdout(*_a, **_k):
        tape.append("evaluate_generation")
        return {"test_events": 0}

    monkeypatch.setattr(pipeline, "evaluate_generation", no_holdout)

    summary = _run(cfg)

    assert tape == [*RESOLVE, *TRAIN, "evaluate_generation", "refresh_ttl", "spark_stop"]
    assert list(summary) == BASE_KEYS
    assert summary["decision"] == "skipped" and summary["metrics"] == {"test_events": 0}


def test_a_run_rejected_by_the_metric_gate(tmp_path, reg, tape):
    cfg = _als_cfg(tmp_path, reg)
    seed_strong(reg, ALS)

    summary = _run(cfg)

    assert tape == [*RESOLVE, *TRAIN, *REGISTER, "refresh_ttl", "spark_stop"]
    assert list(summary) == BASE_KEYS
    assert summary["decision"] == "rejected"


def test_a_training_failure_rejects_no_version(tmp_path, reg, monkeypatch, tape):
    cfg = _als_cfg(tmp_path, reg)
    monkeypatch.setattr(pipeline, "train_als", _boom(tape, "train"))

    with pytest.raises(RuntimeError, match="exploded"):
        _run(cfg)

    assert tape == [*RESOLVE, "preflight", "spark", "train", *STOPPED_AFTER_ERROR]


@pytest.mark.parametrize(
    ("owner", "name", "step", "before", "rejected", "label"),
    [
        ("ranker_stage", "run_stage", "gbdt", [], [ALS], "gbdt stage"),
        ("two_tower_stage", "run_stage", "two_tower", ["gbdt"], [ALS, GBDT], "two-tower stage"),
        ("two_tower_stage", "collect_pairs", "pairs", ["gbdt"], [ALS, GBDT], "two-tower stage"),
        (None, "publish_generation", "publish", ["gbdt", "two_tower"], [ALS, GBDT, TWO_TOWER], "publish"),
    ],
)
def test_a_failure_before_the_switch_rejects_the_evaluated_versions(
    tmp_path, reg, monkeypatch, tape, caplog, owner, name, step, before, rejected, label
):
    cfg = _three_model_cfg(tmp_path, reg, monkeypatch)
    seed_weak(reg, ALS, GBDT, TWO_TOWER)
    monkeypatch.setattr(getattr(pipeline, owner) if owner else pipeline, name, _boom(tape, step))

    with (
        caplog.at_level(logging.ERROR, logger="recsys.pipeline"),
        pytest.raises(RuntimeError, match="exploded"),
    ):
        _run(cfg)

    assert tape == [
        *RESOLVE, *STAGE_INPUTS, *TRAIN, *REGISTER, *before, step,
        *[f"mark_rejected {model}: {label} failed: RuntimeError" for model in rejected],
        *STOPPED_AFTER_ERROR,
    ]  # fmt: skip
    (record,) = [r for r in caplog.records if r.name == "recsys.pipeline"]
    assert record.getMessage() == f"{label} of g1 failed, candidates rejected: RuntimeError"
    assert record.exc_info and record.exc_info[0] is RuntimeError


def test_an_apply_failure_rejects_no_version(tmp_path, reg, monkeypatch, tape):
    cfg = _als_cfg(tmp_path, reg)
    monkeypatch.setattr(pipeline.rc, "apply", _boom(tape, "apply"))

    with pytest.raises(RuntimeError, match="exploded"):
        _run(cfg)

    assert tape == [*RESOLVE, *TRAIN, *REGISTER, "publish", "apply", *STOPPED_AFTER_ERROR]
