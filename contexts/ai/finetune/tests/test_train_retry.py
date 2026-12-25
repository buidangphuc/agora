"""The training retry after an out-of-memory error, and the status of each failed end."""

import dataclasses
import json
import math

import pytest

from datascience.components.model_trainer import ModelTrainer, _nan_guard_callback
from datascience.config.configuration import ConfigurationManager
from datascience.constants import paths

OOM = RuntimeError("CUDA out of memory")
NAN = RuntimeError("loss is nan")


class ScriptedTrainer(ModelTrainer):
    def __init__(self, config, outcomes):
        super().__init__(config)
        self.outcomes = outcomes
        self.batch_sizes = []

    def _run(self, batch_size):
        self.batch_sizes.append(batch_size)
        outcome = self.outcomes[len(self.batch_sizes) - 1]
        if outcome is not None:
            raise outcome


@pytest.fixture()
def trainer(tmp_artifacts, monkeypatch):
    monkeypatch.setattr(paths, "ensure_dirs", lambda: None)

    def _trainer(outcomes, batch_size=8, retry=True):
        config = dataclasses.replace(
            ConfigurationManager().trainer(), train_batch_size=batch_size, oom_auto_retry=retry
        )
        return ScriptedTrainer(config, outcomes)

    return _trainer


def _status():
    return json.loads(paths.RUN_STATUS.read_text())


@pytest.mark.parametrize(
    ("batch_size", "outcomes", "batch_sizes"),
    [
        pytest.param(8, [None], [8], id="no error"),
        pytest.param(8, [OOM, None], [8, 4], id="half the batch"),
        pytest.param(1, [OOM, None], [1, 1], id="never below one"),
    ],
)
def test_training_ends_done_with_at_most_one_retry(trainer, batch_size, outcomes, batch_sizes):
    t = trainer(outcomes, batch_size)
    t.train()
    assert t.batch_sizes == batch_sizes
    assert _status() == {"stage": "train", "state": "done"}


@pytest.mark.parametrize(
    ("outcomes", "retry", "batch_sizes"),
    [
        pytest.param([OOM, RuntimeError("CUDA out of memory again")], True, [8, 4], id="out of memory twice"),
        pytest.param([OOM], False, [8], id="retry switched off"),
        pytest.param([NAN], True, [8], id="diverged loss"),
        pytest.param([KeyboardInterrupt("stopped")], True, [8], id="interrupted"),
    ],
)
def test_any_other_end_is_a_failed_run(trainer, outcomes, retry, batch_sizes):
    t = trainer(outcomes, retry=retry)
    with pytest.raises(type(outcomes[-1])) as exc_info:
        t.train()
    assert exc_info.value is outcomes[-1]
    assert t.batch_sizes == batch_sizes
    assert _status() == {"stage": "train", "state": "failed", "error": str(outcomes[-1])}


@pytest.mark.parametrize("loss", [math.nan, math.inf])
def test_a_diverged_loss_stops_training(loss):
    with pytest.raises(RuntimeError, match="loss is"):
        _nan_guard_callback().on_log(None, None, None, logs={"loss": loss})


@pytest.mark.parametrize("logs", [{"loss": 0.0}, {"eval_loss": 1.0}, None])
def test_a_finite_or_absent_loss_does_not_stop_training(logs):
    _nan_guard_callback().on_log(None, None, None, logs=logs)
