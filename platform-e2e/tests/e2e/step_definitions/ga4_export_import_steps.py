"""GA4 export import, attributed channel funnel and reconciliation (add-ga4-export-import).

Black box. The import runs inside the consumer; the job is triggered with the thin CLI client:

    docker exec <TEAM_ANALYTICS_CONTAINER> /ga4import --date YYYY-MM-DD

(exit 0 on HTTP 200 from the consumer's internal trigger, non-zero + stderr text otherwise).
The consumer must run with MOCK_DATA=ga4export, GA4_EXPORT_DATASET=fixture and
GA4_EXPORT_FIXTURE_DIR=/data/ga4_fixture (stack override must set them; the e2e cannot change the
consumer's env). Override the command with GA4_IMPORT_CMD (shell template, `{date}` substituted).
The fixture is a Parquet file named `events_YYYYMMDD.parquet` in GA4 export schema (event_date,
event_timestamp micros, event_name, user_pseudo_id, event_params[{key,value{string_value,int_value}}],
traffic_source{name,medium,source}) docker-cp'd into the consumer's /data. Warehouse state is read
back with tii_support.warehouse_query.
Spec scenario names are echoed by the feature scenarios.
"""

from __future__ import annotations

import os
import random
import shlex
import shutil
import statistics
import subprocess
import tempfile
import time
import uuid
from datetime import date, datetime, timedelta, timezone
from pathlib import Path
from typing import Any

import httpx
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import adq_support as adq
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import tii_support as tii
from tests.e2e.support.world import World

_FUNNEL = "/platform.analytics.v1.AnalyticsQueryService/GetChannelFunnel"
JOB_TIMEOUT_S = 900
UTC = timezone.utc


def _x(world: World) -> dict:
    return world.state.extra


def _compact(d: date) -> str:
    return d.strftime("%Y%m%d")


def _fresh_date(taken: set[date] | None = None) -> date:
    """A date far in the past: no live traffic and no daily run ever touches it."""
    while True:
        d = date(2001, 1, 1) + timedelta(days=random.randint(0, 3000))
        if not taken or d not in taken:
            return d


# ── fixture ──────────────────────────────────────────────────────────────
def _session(user: str, sid: int, campaign: str, minutes: list[datetime], **kw: Any) -> dict:
    return {
        "user": user,
        "sid": sid,
        "source": kw.get("source", "google"),
        "medium": kw.get("medium", "cpc"),
        "campaign": campaign,
        "page": kw.get("page", "https://agora.test/p/1"),
        "times": minutes,
    }


def _write_fixture(day: date, sessions: list[dict], extra_rows: list[tuple] | None = None) -> Path:
    import duckdb

    root = Path(tempfile.mkdtemp(prefix="ga4-fx-"))
    out = root / "ga4_fixture"
    out.mkdir()
    con = duckdb.connect()
    con.execute(
        "CREATE TABLE ev(event_date VARCHAR, event_timestamp BIGINT, event_name VARCHAR, "
        "user_pseudo_id VARCHAR, event_params STRUCT(key VARCHAR, value STRUCT(string_value "
        "VARCHAR, int_value BIGINT, float_value DOUBLE, double_value DOUBLE))[], traffic_source STRUCT(name VARCHAR, medium VARCHAR, "
        "source VARCHAR))"
    )

    def sp(key: str, s: str | None = None, i: int | None = None) -> dict:
        return {
            "key": key,
            "value": {"string_value": s, "int_value": i, "float_value": None, "double_value": None},
        }

    rows = []
    for s in sessions:
        params = [
            sp("ga_session_id", i=s["sid"]),
            sp("source", s["source"]),
            sp("medium", s["medium"]),
            sp("campaign", s["campaign"]),
            sp("page_location", s["page"]),
        ]
        ts = {"name": s["campaign"], "medium": s["medium"], "source": s["source"]}
        for t in s["times"]:
            rows.append(
                (
                    _compact(day),
                    int(t.timestamp() * 1_000_000),
                    "view_item",
                    s["user"],
                    params,
                    ts,
                )
            )
    for r in extra_rows or []:
        rows.append(r)
    if rows:
        con.executemany("INSERT INTO ev VALUES (?,?,?,?,?,?)", rows)
    con.execute(f"COPY ev TO '{out / ('events_' + _compact(day) + '.parquet')}' (FORMAT PARQUET)")
    con.close()
    return out


def _stage(fixture_dir: Path, container: str) -> None:
    res = subprocess.run(
        ["docker", "cp", str(fixture_dir), f"{container}:/data/"],
        capture_output=True,
        text=True,
        timeout=600,
    )
    assert res.returncode == 0, f"docker cp of the GA4 fixture failed: {res.stderr.strip()}"
    shutil.rmtree(fixture_dir.parent, ignore_errors=True)


def _register(world: World, day: date, sessions: list[dict], **kw: Any) -> None:
    x = _x(world)
    d = _write_fixture(day, sessions, **kw)
    _stage(d, tii.analytics_container())
    x.setdefault("g4_dates", []).append(day)
    x["g4_date"] = day


def _t(day: date, hh: int, mm: int) -> datetime:
    return datetime(day.year, day.month, day.day, hh, mm, tzinfo=UTC)


# ── job runner ───────────────────────────────────────────────────────────
def _run_job(day: date | str, overrides: dict[str, str | None] | None = None) -> tuple[Any, float]:
    """Run the thin CLI inside the consumer container. `overrides` only reach the CLI process
    (e.g. GA4_RECONCILE_MAX_DIFF_RATIO); the consumer's own env is fixed by the stack."""
    iso = day if isinstance(day, str) else day.isoformat()
    template = os.getenv("GA4_IMPORT_CMD")
    run_env = None
    if template:
        cmd = shlex.split(template.format(date=iso))
        run_env = {**os.environ, **{k: v for k, v in (overrides or {}).items() if v is not None}}
    else:
        cmd = ["docker", "exec"]
        for k, v in (overrides or {}).items():
            if v is not None:
                cmd += ["-e", f"{k}={v}"]
        cmd += [tii.analytics_container(), "/ga4import", "--date", iso]
    t0 = time.monotonic()
    proc = subprocess.run(
        cmd, capture_output=True, text=True, timeout=JOB_TIMEOUT_S, env=run_env, check=False
    )
    return proc, time.monotonic() - t0


def _run(world: World, day: date | str, overrides: dict[str, str | None] | None = None) -> None:
    proc, elapsed = _run_job(day, overrides)
    x = _x(world)
    x["g4_proc"], x["g4_elapsed"] = proc, elapsed


def _ok(world: World) -> None:
    proc = _x(world)["g4_proc"]
    assert (
        proc.returncode == 0
    ), f"ga4import exited {proc.returncode}: {(proc.stderr or proc.stdout).strip()[:500]}"


def _sessions_rows(day: date) -> list[tuple]:
    return sorted(
        tii.warehouse_query(
            "SELECT export_date, user_pseudo_id, session_id, source, medium, campaign, "
            "landing_page, ts, ended_at FROM ga4_sessions WHERE export_date = ?",
            [day],
        ),
        key=repr,
    )


# ── Givens: fixtures ─────────────────────────────────────────────────────
@given(parsers.parse("a GA4 fixture day with {n:d} sessions of {u:d} distinct users"))
def fixture_day(world: World, n: int, u: int) -> None:
    day = _fresh_date()
    users = [f"{random.randint(10**8, 10**9)}.{uuid.uuid4().hex[:6]}" for _ in range(u)]
    sessions = [
        _session(users[i % u], 1000 + i, f"camp-{i}", [_t(day, 10, i), _t(day, 10, i + 5)])
        for i in range(n)
    ]
    _register(world, day, sessions)


@given(
    parsers.parse(
        'a GA4 export for today with a "spring" session and a "summer" session for two visitors'
    )
)
def fixture_today_channels(world: World) -> None:
    x = _x(world)
    rid = tii.run_id()
    now = datetime.now(UTC)
    day = now.date()
    x["g4_clients"] = {
        "spring": f"{random.randint(10**8, 10**9)}.{rid}1",
        "summer": f"{random.randint(10**8, 10**9)}.{rid}2",
    }
    x["g4_campaigns"] = {"spring": f"spring-{rid}", "summer": f"summer-{rid}"}
    sessions = [
        _session(
            x["g4_clients"][k],
            3000 + i,
            x["g4_campaigns"][k],
            [now - timedelta(minutes=10), now - timedelta(minutes=2)],
        )
        for i, k in enumerate(("spring", "summer"))
    ]
    _register(world, day, sessions)


@given("the ga4import job has run for the fixture date")
def job_has_run(world: World) -> None:
    _run(world, _x(world)["g4_date"])
    _ok(world)


# ── Whens: job ───────────────────────────────────────────────────────────
@when("the ga4import job runs for the fixture date")
def run_fixture_date(world: World) -> None:
    _run(world, _x(world)["g4_date"])


# ── Thens: import ────────────────────────────────────────────────────────
@then(parsers.parse("ga4_sessions holds exactly {n:d} rows for that date"))
def sessions_count(world: World, n: int) -> None:
    _ok(world)
    rows = _sessions_rows(_x(world)["g4_date"])
    assert len(rows) == n, rows


@then("every one of those rows has a source, a medium and a session id")
def sessions_nonempty(world: World) -> None:
    _ok(world)
    for r in _sessions_rows(_x(world)["g4_date"]):
        assert r[2] not in (None, "") and r[3] and r[4], r


# ── Channel funnel ───────────────────────────────────────────────────────
def _admin(world: World) -> str:
    return adq.admin_token(world)


def _funnel(token: str | None, frm: datetime, to: datetime) -> httpx.Response:
    fmt = "%Y-%m-%dT%H:%M:%SZ"
    return pe.post_json(_FUNNEL, {"from": frm.strftime(fmt), "to": to.strftime(fmt)}, token)


@when("one visitor posts 4 views and the other visitor posts 2 views, each with their GA client id")
def post_attributed_views(world: World) -> None:
    x = _x(world)
    cookie = f"agora_consent=v=1&a=1&m=0&p=0&ts={int(time.time())}"
    for key, n in (("spring", 4), ("summer", 2)):
        anon = f"e2e-g4-anon-{uuid.uuid4()}"
        for _ in range(n):
            beacon = tii.view(
                f"e2e-g4-sess-{tii.run_id()}",
                eventId=str(uuid.uuid4()),
                anonymousId=anon,
                gaClientId=x["g4_clients"][key],
            )
            resp = httpx.post(
                f"{tii.gateway_url()}/api/track",
                json=[beacon],
                headers={"Cookie": cookie},
                timeout=15,
            )
            assert resp.status_code == 202, (resp.status_code, resp.text[:300])


@then("the p95 latency is under 2 seconds")
def p95(world: World) -> None:
    lat = sorted(_x(world)["g4_lat"])
    p = statistics.quantiles(lat, n=100)[94]
    assert p < 2.0, f"p95={p:.2f}s"


# ── Reconciliation ───────────────────────────────────────────────────────
