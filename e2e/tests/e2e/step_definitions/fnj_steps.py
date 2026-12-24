"""Steps for forecast/nightly_forecast.feature (capability demand-forecast-job).

Black box: the job runs as the real forecast image on the stack network (fnj_job_flow) over the real
analytics export after one paid order (shared with the ofb scenario); its output is read from the stack
Redis DB 3 and from the process (exit code, stdout, stderr).

The scenario deletes `fc:v1:meta` before the run so a present meta can only come from that run. Scenarios
that read or assert the shared `fc:v1:meta` must not run in parallel with each other.
"""

from __future__ import annotations

import json
from dataclasses import dataclass
from datetime import timedelta

import pytest
from pytest_bdd import given, then, when

from tests.e2e.flows import fnj_job_flow as job
from tests.e2e.step_definitions import ofb_steps as ofb
from tests.e2e.support.vietnam_time import vietnam_today

LGBM = "lgbm_quantile_v1"
BASELINE = "seasonal_naive_v1"


@dataclass
class Ctx:
    result: job.Result | None = None
    shared: ofb.Shared | None = None


@pytest.fixture
def fnj():
    return Ctx()


def _redis_get(key: str) -> str | None:
    r = job.Redis()
    try:
        return r.get(key)
    finally:
        r.close()


def _payload(key: str) -> dict:
    raw = _redis_get(key)
    assert raw is not None, f"{key} is not in Redis DB {job.REDIS_DB}"
    return json.loads(raw)


def _run(c: Ctx, as_of: str) -> None:
    r = job.Redis()
    try:
        r.delete(job.META_KEY)
    finally:
        r.close()
    c.result = job.run_job(as_of=as_of)


def _assert_exit(c: Ctx, code: int) -> None:
    assert c.result is not None, "the job did not run"
    assert c.result.exit_code == code, (
        f"exit {c.result.exit_code}, wanted {code}\nstdout: {c.result.stdout[-1500:]}\n"
        f"stderr: {c.result.stderr[-1500:]}"
    )


@given("a paid order has reached the analytics export")
def paid_order_exported(fnj):
    fnj.shared = ofb._wait_export(ofb._shared())


@when("the forecast job runs over the analytics export with AS_OF 09:45 tomorrow in Vietnam")
def run_job_stack(fnj):
    tomorrow = vietnam_today() + timedelta(days=1)
    _run(fnj, f"{tomorrow.isoformat()}T02:45:00Z")


@then("fc:v1:meta has status ok and the paid order's listings each have a key")
def stack_meta_and_keys(fnj):
    _assert_exit(fnj, 0)
    meta = _payload(job.META_KEY)
    assert meta["status"] == "ok", meta
    r = job.Redis()
    try:
        for lid in fnj.shared.listings:
            found = r.keys(f"fc:v1:seller:*:{lid}")
            assert len(found) == 1, (lid, found)
    finally:
        r.close()


@then(
    "every fc:v1 payload carries lgbm_quantile_v1 only if the meta wape is lower than baseline_wape"
)
def label_never_overstates(fnj):
    meta = _payload(job.META_KEY)
    r = job.Redis()
    try:
        keys = r.keys("fc:v1:seller:*")
    finally:
        r.close()
    assert keys, "no listing payload to check"
    labels = {meta["model_version"]}
    for k in keys:
        labels.add(_payload(k)["model_version"])
    assert labels <= {LGBM, BASELINE}, labels
    if LGBM in labels:
        assert meta["wape"] is not None and meta["baseline_wape"] is not None, meta
        assert meta["wape"] < meta["baseline_wape"], meta
