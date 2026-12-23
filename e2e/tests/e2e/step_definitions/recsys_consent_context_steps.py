"""Steps for recsys-consent-and-context (capability recommendations).

Black box, nothing mocked and nothing in-process:
  * dataset scenarios run the real featurestore job image (`dataset`) on synthetic warehouse
    inputs written by a throw-away driver run inside that image, and read the v2 datasets back;
  * nearline scenarios produce protobuf EventEnvelope/TrackingEvent messages (hand-encoded from the public
    proto, field numbers per contracts) onto a scratch Kafka topic, drain it with the real recsys image
    (`python -m recsys.nearline`, drain mode) and read the stack's Redis through redis-cli;
  * the export scenario posts beacons through the gateway and reads the analytics volume.
Environment: KAFKA_BROKERS (host side, e.g. localhost:19092), STACK_NETWORK (e.g. agora_default),
REDIS_CONTAINER (default agora-redis-1), RECSYS_IMAGE, FEATURESTORE_IMAGE.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import tempfile
import time
import uuid
from datetime import datetime
from pathlib import Path

import httpx
import pytest
from pytest_bdd import then, when

from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from tests.e2e.flows import fsm_job_flow as fsm
from tests.e2e.support import tii_support as tii
from tests.e2e.support.world import World

_TIMEOUT_S = 600
EXPORT_WAIT_S = float(os.getenv("RGD_EXPORT_WAIT_S", "390"))

# ── in-image drivers (run inside featurestore, which has duckdb + pyarrow) ───────────────
_EXPORT = r"""
import json
import duckdb
plan = json.load(open("/work/plan.json"))
src = "read_parquet('/data/tracking_events.parquet')"
cols = [c[0] for c in duckdb.execute("DESCRIBE SELECT * FROM " + src).fetchall()]
cur = duckdb.execute("SELECT * FROM " + src + " WHERE ga_client_id = ?", [plan["ga_client_id"]])
names = [d[0] for d in cur.description]
rows = [dict(zip(names, r)) for r in cur.fetchall()]
print(json.dumps({"columns": cols, "rows": rows}, default=str))
"""


def _in_image(script: str, plan: dict, mounts: list[str], *, rw: bool = False) -> tuple[dict, Path]:
    work = Path(tempfile.mkdtemp(prefix="rcc-drv-"))
    (work / "driver.py").write_text(script)
    (work / "plan.json").write_text(json.dumps(plan))
    work.chmod(0o777)
    args = ["docker", "run", "--rm", "-v", f"{work}:/work{'' if rw else ':ro'}", *mounts]
    args += ["--entrypoint", "python", fsm.image(), "/work/driver.py"]
    proc = subprocess.run(args, capture_output=True, text=True, timeout=_TIMEOUT_S, check=False)
    assert proc.returncode == 0, f"driver failed:\n{proc.stderr[-2000:]}"
    return json.loads(proc.stdout.strip().splitlines()[-1]), work


@pytest.fixture
def rcc():
    ctx = {"offline": fsm.new_offline_dir(), "work": [], "cleanup": []}
    yield ctx
    fsm.drop_offline_dir(ctx["offline"])
    for p in ctx["work"]:
        shutil.rmtree(p, ignore_errors=True)
    for fn in ctx["cleanup"]:
        fn()


def _naive(dt: datetime) -> str:
    return dt.strftime("%Y-%m-%dT%H:%M:%S")


# ── Governed datasets ─────────────────────────────────────────────────────────────────────────────
def _events(user: str, listing: str, n: int, at: datetime, granted: bool) -> list[dict]:
    return [
        {"user": user, "listing": f"{listing}-{i}", "at": _naive(at), "granted": granted}
        for i in range(n)
    ]


# ── Nearline ──────────────────────────────────────────────────────────────────────────────────────
_VIEW, _BEGIN_CHECKOUT, _VIEW_CART = 1, 6, 11


def _varint(n: int) -> bytes:
    out = bytearray()
    while True:
        b = n & 0x7F
        n >>= 7
        out.append(b | (0x80 if n else 0))
        if not n:
            return bytes(out)


def _f_varint(num: int, v: int) -> bytes:
    return _varint(num << 3) + _varint(v) if v else b""


def _f_bytes(num: int, v: bytes) -> bytes:
    return _varint(num << 3 | 2) + _varint(len(v)) + v if v else b""


def _f_str(num: int, v: str) -> bytes:
    return _f_bytes(num, v.encode())


def _envelope(
    actor: str, etype: int, listing: str, session: str, category: str, personalization: bool | None
) -> bytes:
    """EventEnvelope{event_id=1,type=2,occurred_at=3,principal=4,payload=7} around a TrackingEvent.

    personalization None = no consent field (26) at all; otherwise ConsentState{personalization=3, version=4}.
    """
    consent = (
        b"" if personalization is None else (_f_varint(3, int(personalization)) + _f_varint(4, 1))
    )
    event = (
        _f_varint(1, etype)
        + _f_str(2, listing)
        + _f_str(3, session)
        + _f_str(19, category)
        + (_f_bytes(26, consent) if personalization is not None else b"")
    )
    now = time.time()
    ts = _f_varint(1, int(now)) + _f_varint(2, int((now % 1) * 1e9))
    principal = _f_str(1, actor) + _f_varint(2, 2)  # PRINCIPAL_TYPE_USER
    return (
        _f_str(1, str(uuid.uuid4()))
        + _f_str(2, "platform.analytics.v1.TrackingEvent")
        + _f_bytes(3, ts)
        + _f_bytes(4, principal)
        + _f_bytes(7, event)
    )


def _redis(*args: str) -> str:
    name = os.getenv("REDIS_CONTAINER", "agora-redis-1")
    proc = subprocess.run(
        ["docker", "exec", name, "redis-cli", *args],
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    assert proc.returncode == 0, proc.stderr
    return proc.stdout.strip()


def _scan(pattern: str) -> list[str]:
    out = _redis("--scan", "--pattern", pattern)
    return [k for k in out.splitlines() if k]


def _drain(rcc, topic: str) -> str:
    """Run `python -m recsys.nearline` until the scratch topic has been idle for 10 s; return its log."""
    s = get_settings()
    brokers_in_net = os.getenv("NEARLINE_E2E_BROKERS", "redpanda:9092")
    args = ["docker", "run", "--rm", "--network", s.stack_network]
    env = {
        "KAFKA_BROKERS": brokers_in_net,
        "KAFKA_ANALYTICS_TOPIC": topic,
        "NEARLINE_CONSUMER_GROUP": f"e2e-rcc-{uuid.uuid4().hex[:8]}",
        "NEARLINE_START_OFFSET": "earliest",
        "NEARLINE_IDLE_EXIT_SECONDS": "10",
        "REDIS_HOST": "redis",
        "REDIS_PORT": "6379",
    }
    for k, v in env.items():
        args += ["-e", f"{k}={v}"]
    args += ["--entrypoint", "python", s.recsys_image, "-m", "recsys.nearline"]
    proc = subprocess.run(args, capture_output=True, text=True, timeout=_TIMEOUT_S, check=False)
    log = proc.stdout + proc.stderr
    assert proc.returncode == 0, f"nearline consumer exited {proc.returncode}:\n{log[-3000:]}"
    return log


@when("the nearline consumer drains the topic")
def drain(rcc):
    rcc["log"] = _drain(rcc, rcc["topic"])


# ── Export ────────────────────────────────────────────────────────────────────────────────────────
_SEVEN = (
    "consent_personalization",
    "consent_version",
    "item_list_id",
    "position",
    "session_source",
    "session_medium",
    "session_campaign",
)


@when("a visitor who refused personalisation views those listings")
def refusing_visitor_views(world: World):
    x = world.state.extra
    client = f"{uuid.uuid4().int % 10**9}.{int(time.time())}"
    session, anonymous = f"e2e-rcc-{tii.run_id()}", f"e2e-rcc-{uuid.uuid4()}"
    beacons = [
        tii.view(
            session,
            eventId=str(uuid.uuid4()),
            listingId=listing.listing_id,
            anonymousId=anonymous,
            gaClientId=client,
        )
        for listing in x["recs_listings"]
    ]
    resp = httpx.post(
        f"{tii.gateway_url()}{ep.TRACK}",
        json=beacons,
        headers={"Cookie": f"agora_consent=v=1&a=1&m=0&p=0&ts={int(time.time())}"},
        timeout=15,
    )
    assert resp.status_code == 202, f"{resp.status_code}: {resp.text[:300]}"
    x.update(rcc_client=client, rcc_views=len(beacons))


@when("the export cycle completes")
def export_completes(world: World):
    x = world.state.extra
    client = x["rcc_client"]
    deadline = time.monotonic() + EXPORT_WAIT_S
    last: dict = {}
    while True:
        last, work = _in_image(
            _EXPORT, {"ga_client_id": client}, ["-v", f"{fsm.analytics_volume()}:/data:ro"]
        )
        shutil.rmtree(work, ignore_errors=True)
        if len(last["rows"]) >= x["rcc_views"]:
            break
        assert (
            time.monotonic() < deadline
        ), f"the export never held the visitor's views in {EXPORT_WAIT_S}s: {last}"
        time.sleep(10.0)
    x["rcc_export"] = last


@then("the exported tracking Parquet has the seven consent and context columns")
def seven_columns(world: World):
    cols = set(world.state.extra["rcc_export"]["columns"])
    missing = [c for c in _SEVEN if c not in cols]
    assert not missing, f"exported tracking Parquet lacks columns {missing}"


@then("the visitor's exported views say personalisation was refused")
def views_refused(world: World):
    for row in world.state.extra["rcc_export"]["rows"]:
        assert row["consent_personalization"] is False and int(row["consent_version"]) == 1, row
