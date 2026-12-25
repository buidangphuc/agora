"""How the perf sweep scores a trial and picks a config."""

import pytest

from datascience.perf import runner
from datascience.perf.workloads import infer

MILLISECONDS = {"short": 10.0, "long": 100.0}
CONFIG = {"backend": "torch", "precision": "fp32", "batch_size": 4}


class TimedTarget:
    new_tokens = 8

    def predictor(self, backend, precision):
        return lambda batch: MILLISECONDS[batch[0]]

    def inputs(self, length, batch_size):
        return [length] * batch_size


@pytest.mark.parametrize("lengths", [["short", "long"], ["long", "short"]])
def test_an_inference_trial_is_scored_on_its_worst_input_length(monkeypatch, lengths):
    monkeypatch.setattr(infer, "time_ms", lambda fn, iters, warmup: [fn()] * iters)
    scored = infer.InferWorkload(TimedTarget(), lengths, iters=3).trial(CONFIG)
    worst = {"p50_ms": 100.0, "p99_ms": 100.0, "throughput": 40.0, "tokens_per_s": 320.0}
    assert {key: scored[key] for key in worst} == worst
    assert scored["by_length"]["short"]["throughput"] == 400.0


@pytest.mark.parametrize(
    ("metrics", "limits", "broken"),
    [
        ({"p99_ms": 50}, {"p99_ms": {"max": 50}}, []),
        ({"throughput": 50}, {"throughput": {"min": 50}}, []),
        ({"throughput": 49}, {"throughput": {"min": 50}}, ["throughput"]),
        ({}, {"throughput": {"min": 50}, "p99_ms": {"max": 50}}, []),
        (
            {"throughput": 49, "p99_ms": 51},
            {"throughput": {"min": 50}, "p99_ms": {"max": 50}},
            ["throughput", "p99_ms"],
        ),
    ],
)
def test_a_limit_is_broken_only_beyond_its_value(metrics, limits, broken):
    assert [line.split("=")[0] for line in runner.violations(metrics, limits)] == broken


def trial(name, feasible=True, **metrics):
    return {"config": name, "feasible": feasible, "metrics": metrics}


def test_the_pick_follows_the_mode_among_measured_allowed_trials():
    trials = [
        trial("slow", p99_ms=9),
        trial("fast", p99_ms=3),
        trial("unmeasured", throughput=1),
        trial("refused low", feasible=False, p99_ms=1),
        trial("refused high", feasible=False, p99_ms=99),
    ]
    assert runner.pick(trials, "p99_ms", "min")["config"] == "fast"
    assert runner.pick(trials, "p99_ms", "max")["config"] == "slow"
    assert runner.pick(trials[2:], "p99_ms", "min") is None


class BatchWorkload:
    name, role = "batches", "infer"

    def space(self, grid):
        return runner.grid_points(grid)

    def trial(self, cfg):
        return {"throughput": cfg["batch_size"] * 10.0, "p99_ms": float(cfg["batch_size"])}


@pytest.fixture()
def any_box(monkeypatch):
    fingerprint = {"hw_id": "box"}
    monkeypatch.setattr(runner, "assert_role", lambda role, fp: fp)
    return fingerprint


def test_a_sweep_honours_a_min_limit(tmp_artifacts, any_box):
    grid = {"batch_size": [1, 2, 4]}
    limits = {"throughput": {"min": 20}}
    result = runner.sweep(BatchWorkload(), grid, "p99_ms", "min", limits, fp=any_box, track=False)
    assert result["chosen"] == {"batch_size": 2}


def test_a_sweep_without_an_allowed_config_fails_and_stores_nothing(tmp_artifacts, any_box):
    limits = {"throughput": {"min": 1000}}
    with pytest.raises(RuntimeError, match="no feasible config in 2 trials"):
        runner.sweep(BatchWorkload(), {"batch_size": [1, 2]}, "throughput", "max", limits, fp=any_box, track=False)
    assert list(tmp_artifacts.rglob("batches.json")) == []
