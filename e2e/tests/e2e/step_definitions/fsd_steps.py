"""Steps for featurestore-datasets (area fsd-e2e).

Black box: tracking beacons through the gateway edge (`POST /api/track`), favourites through the
gateway RPCs, the dataset job (`python -m featurestore dataset`) and the recsys ALS job as the real
images on the stack network. The analytics export is observed on the analytics volume, the
dataset in a temp offline dir, the model registry in the stack Redis through the recsys job driver.
No scenario touches a container of the stack.

One batch of tracked activity is shared by the whole module (see `_shared`): the first scenario
that runs creates it and waits for the export cycle (PARQUET_EXPORT_INTERVAL_SECONDS, 300 s
locally); later scenarios find the export already holding it. Override the wait with
FSD_EXPORT_WAIT_S. The dataset built "as of now" after the export is built once per module.
"""

from __future__ import annotations

import atexit
import os
import time
import uuid
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import feature_views as fv
from tests.e2e.flows import fsd_job_flow as fsd
from tests.e2e.flows.recsys_job_flow import run_recsys_job
from tests.e2e.support import efe_support as e
from tests.e2e.support import tii_support as tii
from tests.e2e.support.oic_order_support import Actor, OicWorld, register

EXPORT_WAIT_S = float(os.getenv("FSD_EXPORT_WAIT_S", "390"))
POLL_S = 10.0
DATASET_NAME = "als_interactions"
DATASET_VERSION = fv.VERSIONS[DATASET_NAME]


def _iso(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _parse(ts: str) -> datetime:
    dt = datetime.fromisoformat(str(ts).replace("Z", "+00:00"))
    return dt if dt.tzinfo else dt.replace(tzinfo=timezone.utc)


@dataclass
class Shared:
    world: OicWorld
    b1: Actor
    b2: Actor
    l1: str
    l2: str
    first_event_at: datetime
    exported: bool = False
    built: dict | None = None


_SHARED: Shared | None = None
_OFFLINE_DIRS: list[Path] = []


def _new_offline() -> Path:
    d = fsd.new_offline_dir()
    _OFFLINE_DIRS.append(d)
    return d


@atexit.register
def _cleanup() -> None:
    for d in _OFFLINE_DIRS:
        fsd.drop_offline_dir(d)


def _post_view(listing: str, token: str | None = None, **extra) -> None:
    resp = tii.post_track(
        [tii.view(f"e2e-fsd-{tii.run_id()}", listingId=listing, **extra)], token, personalised=True
    )
    assert resp.status_code == 202 and resp.json().get("accepted") == 1, (
        resp.status_code,
        resp.text[:300],
    )


def _shared() -> Shared:
    """The shared activity, created once.

    b1: two views and a favourite of L1 (weight 2 x 1 + 3 = 5, 3 interactions).
    b2: an anonymous view of L2, then login with the same anonymous id and a second view (weight 2).
    """
    global _SHARED
    if _SHARED is None:
        w = OicWorld()
        e.seller_with_listings(w, 1)
        b1 = register(w, "b1", "buyer")
        b2 = register(w, "b2", "buyer")
        l1 = e.listing_id(w, "L1")
        l2 = f"e2e-fsd-{uuid.uuid4().hex[:10]}"
        first = datetime.now(timezone.utc)
        for _ in range(2):
            _post_view(l1, token=b1.token)
        e.favorite(w, b1, "L1")
        anon = f"e2e-anon-{uuid.uuid4()}"
        _post_view(l2, anonymousId=anon)
        _post_view(l2, token=b2.token, anonymousId=anon)
        _SHARED = Shared(w, b1, b2, l1, l2, first)
    return _SHARED


def _pairs(s: Shared) -> list[list[str]]:
    return [[s.b1.user_id, s.l1], [s.b2.user_id, s.l2]]


def _wait_export(s: Shared) -> None:
    """Poll the analytics volume until the export holds the shared activity."""
    if s.exported:
        return
    deadline = time.monotonic() + EXPORT_WAIT_S
    last: dict = {}
    while time.monotonic() < deadline:
        last = fsd.inspect("probe", pairs=_pairs(s))
        b1_views = last["resolved"].get(f"{s.b1.user_id}|{s.l1}", 0) >= 2
        b1_fact = last["facts"].get(f"{s.b1.user_id}|{s.l1}", 0) >= 1
        b2_views = last["resolved"].get(f"{s.b2.user_id}|{s.l2}", 0) >= 2
        if b1_views and b1_fact and b2_views:
            s.exported = True
            return
        time.sleep(POLL_S)
    raise AssertionError(
        f"the analytics export did not hold the activity in {EXPORT_WAIT_S}s: {last}"
    )


def _build(offline: Path, as_of: str) -> None:
    r = fsd.build_dataset(offline, as_of=as_of)
    assert r.exit_code == 0, f"dataset exited {r.exit_code}:\n{r.output[-3000:]}"


def _inspect_dataset(s: Shared, offline: Path) -> dict:
    return fsd.inspect("datasets", offline, users=[s.b1.user_id, s.b2.user_id])


def _built(s: Shared) -> dict:
    """Build once as of now (after the export holds the activity); cached for the module."""
    _wait_export(s)
    if s.built is None:
        offline = _new_offline()
        as_of = _iso(datetime.now(timezone.utc))
        _build(offline, as_of)
        s.built = {"offline": offline, "as_of": as_of, "inspect": _inspect_dataset(s, offline)}
    return s.built


def _only_file(inspected: dict) -> dict:
    files = inspected["files"]
    assert len(files) == 1, f"expected one dataset file, got {[f['path'] for f in files]}"
    return files[0]


@dataclass
class Ctx:
    shared: Shared | None = None
    data: dict = field(default_factory=dict)


@pytest.fixture
def fsd_ctx():
    return Ctx()


# ── Given ────────────────────────────────────────────────────────────────
@given(
    parsers.parse(
        'a new buyer "{name}" has viewed "{listing}" twice and favourited it, and the export '
        "cycle has completed"
    )
)
def buyer_exported(fsd_ctx, name, listing):
    s = _shared()
    _wait_export(s)
    fsd_ctx.shared = s


# ── scenario 1 ───────────────────────────────────────────────────────────


# ── scenario 2 ───────────────────────────────────────────────────────────
# ── scenario 3 ───────────────────────────────────────────────────────────


# ── scenario 4 ───────────────────────────────────────────────────────────
# ── scenario 5 ───────────────────────────────────────────────────────────
@when("the dataset is built and the recsys ALS job runs on it")
def recsys_on_dataset(fsd_ctx):
    s = fsd_ctx.shared
    built = _built(s)
    fsd_ctx.data["built"] = built
    # The job gets the offline dir read-only and finds the latest snapshot through DATASET_DIR.
    (run,) = run_recsys_job([], [{}], dataset_dir=built["offline"])
    assert run.exit_code == 0, f"the recsys job exited {run.exit_code}:\n{run.log}"
    fsd_ctx.data["run"] = run


@then(
    f"the model the job registered records als_interactions, version {DATASET_VERSION}, the dataset's as_of and "
    "the file SHA-256 from its manifest"
)
def model_names_dataset(fsd_ctx):
    run = fsd_ctx.data["run"]
    manifest = _only_file(fsd_ctx.data["built"]["inspect"])["manifest"]
    version = run.summary["model_version"]
    model = run.state["models"].get(version)
    assert model is not None, f"{version} not in registry: {run.state['models']}\n{run.summary}"
    # The registry records the dataset as the version's lineage tags (name@version, as_of, sha256).
    tags = model.get("tags") or {}
    assert tags.get("lineage.dataset"), f"lineage.dataset tag missing: {tags}"
    name, _, ver = tags["lineage.dataset"].partition("@")
    assert name == DATASET_NAME, tags
    assert ver.lstrip("v") == str(DATASET_VERSION), tags  # the tag reads name@v<version>
    assert _parse(tags["lineage.dataset_as_of"]) == _parse(manifest["as_of"]), (
        tags,
        manifest["as_of"],
    )
    assert tags["lineage.dataset_sha256"] == manifest["file_sha256"], (
        tags,
        manifest["file_sha256"],
    )


# ── scenario 6 ───────────────────────────────────────────────────────────
