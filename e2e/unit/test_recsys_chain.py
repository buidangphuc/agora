"""Unit tests (no stack): which exit codes of the nightly chain's steps count as success."""

import subprocess

import pytest

from src.api import recsys_job

EMPTY = (
    "row count refused view=user_activity@v2 rows=0 previous=none reason=required_view_empty\n"
    "row count refused view=item_popularity@v1 rows=0 previous=none reason=required_view_empty\n"
)
DROPPED = (
    "row count refused view=user_preferences@v1 rows=1 previous=9 "
    "reason=dropped_more_than_50_percent\n"
)
MISMATCH = "parity mismatch view=user_activity entity=u feature=views_7d online=1 offline=2\n"
STEPS = ["featurestore@early", "featurestore", "featurestore-dataset", "recsys"]


def chain(monkeypatch, results):
    replies = iter(results)

    def run(args, **_):
        code, out = next(replies)
        return subprocess.CompletedProcess(args, code, out, "")

    # asdlc: allow-mock the docker command line is external; the chain logic under test is real
    monkeypatch.setattr(recsys_job.subprocess, "run", run)
    return recsys_job.compose_chain("dc")


def test_an_empty_early_run_does_not_stop_the_chain(monkeypatch):
    runs = chain(monkeypatch, [(3, EMPTY), (0, ""), (0, ""), (0, "")])
    assert [r.step for r in runs] == STEPS
    assert all(r.succeeded for r in runs)


@pytest.mark.parametrize(
    "early",
    [(3, EMPTY + DROPPED), (3, EMPTY + MISMATCH), (3, MISMATCH), (3, ""), (2, EMPTY), (1, "")],
)
def test_any_other_early_failure_stops_the_chain(monkeypatch, early):
    runs = chain(monkeypatch, [early])
    assert [r.step for r in runs] == STEPS[:1]
    assert not runs[0].succeeded


def test_an_empty_current_snapshot_stops_the_chain(monkeypatch):
    runs = chain(monkeypatch, [(0, ""), (3, EMPTY)])
    assert [r.step for r in runs] == STEPS[:2]
    assert not runs[-1].succeeded
