"""Steps for forecast-nightly-job (capability demand-forecast-job).

Black box: the job runs as the real forecast image on the stack network (fnj_job_flow); its
output is read from the stack Redis DB 3 and from the process (exit code, stdout, stderr). Controlled
histories are synthetic `order_facts.parquet` files built inside the image; the label-honesty scenario
uses the real analytics export after one paid order (shared with the ofb scenarios). The compose and
CronJob scenarios are static (`docker compose config/run`, `kubectl kustomize`).

Every scenario deletes `fc:v1:meta` before the run so a present meta can only come from that run, and
removes the listing keys it created. Scenarios that read or assert the shared `fc:v1:meta` must not run
in parallel with each other.
"""

from __future__ import annotations

import json
import shutil
import subprocess
import uuid
from dataclasses import dataclass, field
from datetime import date, timedelta
from pathlib import Path

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import fnj_job_flow as job
from tests.e2e.step_definitions import ofb_steps as ofb
from tests.e2e.support.vietnam_time import vietnam_today

ROOT = Path(__file__).resolve().parents[3].parent
GITOPS = ROOT / "infra/gitops"
LGBM = "lgbm_quantile_v1"
BASELINE = "seasonal_naive_v1"
AS_OF_DAY = date(2026, 11, 10)
TTL_LOW, TTL_HIGH = 172700, 172800


@dataclass
class Ctx:
    lines: list = field(default_factory=list)
    names: dict = field(default_factory=dict)
    seller: str = field(default_factory=lambda: f"fnj-s-{uuid.uuid4().hex[:10]}")
    inputs: Path | None = None
    result: job.Result | None = None
    keys_before: list = field(default_factory=list)
    created: set = field(default_factory=set)
    data: dict = field(default_factory=dict)


@pytest.fixture
def fnj():
    c = Ctx()
    yield c
    if c.inputs is not None:
        job.drop(c.inputs)
    if c.created:
        try:
            r = job.Redis()
        except OSError:
            r = None
        if r is not None:
            try:
                r.delete(*c.created)
            finally:
                r.close()
    shutil.rmtree(c.data.get("tmp", ""), ignore_errors=True)
    if c.data.get("compose_project"):
        _compose(c.data["compose_project"], "down", "-v", "--remove-orphans")


def _listing(c: Ctx, name: str) -> str:
    if name not in c.names:
        c.names[name] = f"fnj-l-{uuid.uuid4().hex[:8]}-{name}"
    return c.names[name]


def _key(c: Ctx, name: str) -> str:
    return f"fc:v1:seller:{c.seller}:{_listing(c, name)}"


def _paid_days(c: Ctx, name: str, days: int) -> None:
    lid = _listing(c, name)
    for k in range(1, days + 1):
        day = AS_OF_DAY - timedelta(days=k)
        c.lines.append(
            {"seller": c.seller, "listing": lid, "day": day.isoformat(), "qty": 1 + k % 4}
        )
    c.created.add(f"fc:v1:seller:{c.seller}:{lid}")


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


def _run(c: Ctx, as_of: str, *, from_stack: bool = False) -> None:
    if c.inputs is None and not from_stack:
        c.inputs = job.make_export(c.lines)
    r = job.Redis()
    try:
        r.delete(job.META_KEY)
        c.keys_before = r.keys("fc:v1:*")
    finally:
        r.close()
    c.result = job.run_job(as_of=as_of, inputs=None if from_stack else c.inputs)


def _assert_exit(c: Ctx, code: int) -> None:
    assert c.result is not None, "the job did not run"
    assert c.result.exit_code == code, (
        f"exit {c.result.exit_code}, wanted {code}\nstdout: {c.result.stdout[-1500:]}\n"
        f"stderr: {c.result.stderr[-1500:]}"
    )


# -- Given ------------------------------------------------------------------------------------
@given(parsers.parse("a listing with {days:d} days of paid lines before 2026-11-10"))
def listing_with_history(fnj, days):
    _paid_days(fnj, "L", days)


@given("a paid order has reached the analytics export")
def paid_order_exported(fnj):
    fnj.data["shared"] = ofb._wait_export(ofb._shared())


# -- When -------------------------------------------------------------------------------------
@when(parsers.parse("the forecast job runs with AS_OF {as_of}"))
def run_job_as_of(fnj, as_of):
    _run(fnj, as_of)


@when("the forecast job runs over the analytics export with AS_OF 09:45 tomorrow in Vietnam")
def run_job_stack(fnj):
    tomorrow = vietnam_today() + timedelta(days=1)
    _run(fnj, f"{tomorrow.isoformat()}T02:45:00Z", from_stack=True)


# -- Then: exit codes and writes --------------------------------------------------------------
@then(parsers.parse("the job exits with code {code:d}"))
def exits(fnj, code):
    _assert_exit(fnj, code)


# -- Then: listing keys -----------------------------------------------------------------------
@then(
    "Redis holds the listing key with 14 daily forecasts dated 2026-11-10 to 2026-11-23, each with "
    "0 <= p10 <= p50 <= p90"
)
def key_has_14_days(fnj):
    p = _payload(_key(fnj, "L"))
    assert p["seller_id"] == fnj.seller and p["listing_id"] == _listing(fnj, "L"), p
    assert p["model_version"] in (LGBM, BASELINE), p
    assert p["generated_at"], p
    days = p["daily_forecasts"]
    assert [d["date"] for d in days] == [
        (AS_OF_DAY + timedelta(days=i)).isoformat() for i in range(14)
    ], days
    for d in days:
        assert 0 <= d["p10"] <= d["p50"] <= d["p90"], d


# -- Then: summary ----------------------------------------------------------------------------
# -- Then: label honesty (real analytics export) ----------------------------------------------
@then("fc:v1:meta has status ok and the paid order's listings each have a key")
def stack_meta_and_keys(fnj):
    _assert_exit(fnj, 0)
    meta = _payload(job.META_KEY)
    assert meta["status"] == "ok", meta
    r = job.Redis()
    try:
        for lid in fnj.data["shared"].listings:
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


# -- compose (FNJ-18) -------------------------------------------------------------------------
def _compose(project: str, *args: str, timeout: int = 1800) -> subprocess.CompletedProcess:
    if shutil.which("docker") is None:
        pytest.fail("docker is not installed")
    cmd = ["docker", "compose", "-p", project, "-f", "compose.yaml", *args]
    return subprocess.run(
        cmd, cwd=ROOT, capture_output=True, text=True, timeout=timeout, check=False
    )


def _one(docs: list[dict], kind: str) -> dict:
    found = [d for d in docs if d["kind"] == kind]
    assert len(found) == 1, f"expected exactly one {kind}, rendered {len(found)}"
    return found[0]
