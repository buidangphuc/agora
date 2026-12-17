from __future__ import annotations

import http.server
import json
import os
import re
import threading
import time
from dataclasses import dataclass, field
from datetime import datetime, timedelta, timezone

import httpx

from tests.e2e.support import plp_stack as stack

FOLDER_TITLE = "LLM eval"
DASHBOARD_UIDS = (
    "l1-pass-rate",
    "judge-pass-rate",
    "judge-human-alignment",
    "labeler-reliability",
    "inline-guard",
    "ab-arms",
)
OVERLAY = "platform-e2e/compose/eval-dashboards.override.yaml"
EVAL_DB = "eval_db"
FIXTURE_PORT = int(os.getenv("EVAL_FIXTURE_PORT", "18123"))
LOW_SAMPLE = 20
GUARD_BUDGET_S = 0.8
LOAD_ROWS = 100_000

VIEW_TYPES = {
    "l1_pass_rate": (
        ("ts", "timestamptz"),
        ("feature", "text"),
        ("scenario", "text"),
        ("passed", "bigint"),
        ("total", "bigint"),
    ),
    "judge_pass_rate": (
        ("ts", "timestamptz"),
        ("judge", "text"),
        ("criterion", "text"),
        ("passed", "bigint"),
        ("total", "bigint"),
    ),
    "judge_human_agreement": (
        ("ts", "timestamptz"),
        ("judge", "text"),
        ("fail_precision", "double precision"),
        ("fail_recall", "double precision"),
        ("n_traces", "bigint"),
    ),
    "labeler_reliability": (
        ("ts", "timestamptz"),
        ("labeler_pseudonym", "text"),
        ("gold_accuracy", "double precision"),
        ("self_consistency", "double precision"),
        ("kappa", "double precision"),
        ("n_labels", "int"),
        ("weight", "double precision"),
    ),
    "ab_arm_metrics": (
        ("arm", "text"),
        ("day", "date"),
        ("replies", "bigint"),
        ("card_click_rate", "double precision"),
        ("add_to_cart_rate", "double precision"),
        ("error_rate", "double precision"),
        ("p95_latency_ms", "double precision"),
        ("token_cost", "double precision"),
    ),
}

PANEL_KEYWORDS = {
    ("l1-pass-rate", "rate"): r"pass rate|l1",
    ("judge-pass-rate", "rate"): r"pass rate|judge",
    ("judge-human-alignment", "precision"): r"precision",
    ("judge-human-alignment", "recall"): r"recall",
    ("judge-human-alignment", "table"): r"table|traces|agreement|alignment",
    ("labeler-reliability", "table"): r"reliab|labeller|labeler",
    ("inline-guard", "fail"): r"\bfail\b",
    ("inline-guard", "safe_answer"): r"safe.?answer",
    ("inline-guard", "budget"): r"p95.*guard|guard.*p95|budget",
    ("inline-guard", "regeneration"): r"regenerat.*(p95|latency)|(p95|latency).*regenerat",
    ("inline-guard", "regenerated_pass"): r"regenerated.?pass",
    ("inline-guard", "guard_error"): r"guard.?error",
}


def grafana_url() -> str:
    return os.getenv("GRAFANA_URL", "http://localhost:3001").rstrip("/")


def admin_auth() -> tuple[str, str]:
    return (
        os.getenv("GRAFANA_ADMIN_USER", "admin"),
        os.getenv("GRAFANA_ADMIN_PASSWORD", "admin"),
    )


def prometheus_url() -> str:
    return os.getenv("PROMETHEUS_URL", "http://localhost:9090").rstrip("/")


def get(path: str, *, auth: tuple[str, str] | None = None, **params) -> httpx.Response:
    return httpx.get(f"{grafana_url()}{path}", params=params or None, auth=auth, timeout=30)


def admin_get(path: str, **params) -> httpx.Response:
    return get(path, auth=admin_auth(), **params)


def admin_post(path: str, body: dict) -> httpx.Response:
    return httpx.post(f"{grafana_url()}{path}", json=body, auth=admin_auth(), timeout=30)


def wait_health(timeout_s: float = 120.0) -> None:
    deadline = time.monotonic() + timeout_s
    last = ""
    while time.monotonic() < deadline:
        try:
            r = httpx.get(f"{grafana_url()}/api/health", timeout=5)
            if r.status_code == 200:
                return
            last = f"{r.status_code}"
        except httpx.HTTPError as exc:
            last = str(exc)
        time.sleep(2)
    raise AssertionError(f"grafana /api/health never answered 200 at {grafana_url()}: {last}")


def grafana_container() -> str:
    return os.getenv("GRAFANA_CONTAINER", "agora-grafana-1")


def docker(*args: str, check: bool = True, timeout: int = 240):
    return stack.docker(*args, check=check, timeout=timeout)


def compose_recreate_grafana(*, env: dict[str, str] | None = None, fresh_storage: bool = False) -> None:
    wrapper = os.getenv("DC_WRAPPER", "")
    assert wrapper, "DC_WRAPPER must point at the stack compose wrapper to recreate grafana"
    import subprocess

    run_env = {**os.environ, **(env or {})}
    if fresh_storage:
        subprocess.run([wrapper, "rm", "-sfv", "grafana"], check=True, env=run_env, timeout=240)
    subprocess.run(
        [wrapper, "up", "-d", "--force-recreate", "--no-deps", "grafana"],
        check=True,
        env=run_env,
        timeout=240,
    )
    wait_health()


def restart_grafana() -> None:
    docker("restart", grafana_container())
    wait_health()


def grafana_log() -> str:
    return docker("logs", grafana_container(), check=False).stdout + docker(
        "logs", grafana_container(), check=False
    ).stderr


def provisioning_errors(log: str) -> list[str]:
    return [
        line for line in log.splitlines() if "level=error" in line and "provisioning" in line.lower()
    ]


def folder_uid() -> str:
    r = admin_get("/api/folders")
    assert r.status_code == 200, r.text
    for folder in r.json():
        if folder["title"] == FOLDER_TITLE:
            return folder["uid"]
    raise AssertionError(f"no folder titled {FOLDER_TITLE!r}: {[f['title'] for f in r.json()]}")


def folder_dashboards() -> list[dict]:
    r = admin_get("/api/search", folderUIDs=folder_uid(), type="dash-db")
    assert r.status_code == 200, r.text
    return r.json()


def dashboard(uid: str) -> dict:
    r = admin_get(f"/api/dashboards/uid/{uid}")
    assert r.status_code == 200, f"{uid}: {r.status_code} {r.text[:200]}"
    return r.json()["dashboard"]


def panels(dash: dict) -> list[dict]:
    out: list[dict] = []
    for p in dash.get("panels", []):
        out.append(p)
        out.extend(p.get("panels", []))
    return out


def panel_by_title(dash: dict, title: str) -> dict:
    for p in panels(dash):
        if p.get("title") == title:
            return p
    raise AssertionError(f"{dash['uid']}: no panel titled {title!r}: {[p.get('title') for p in panels(dash)]}")


def panel_by_keyword(uid: str, key: str) -> dict:
    pattern = re.compile(PANEL_KEYWORDS[(uid, key)], re.IGNORECASE)
    found = [p for p in panels(dashboard(uid)) if p.get("targets") and pattern.search(p.get("title", ""))]
    assert found, f"{uid}: no panel whose title matches /{pattern.pattern}/"
    return found[0]


def _iso(ts: datetime) -> str:
    return ts.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")


def _interpolate(expr: str) -> str:
    return (
        expr.replace("$__rate_interval", "5m")
        .replace("${__rate_interval}", "5m")
        .replace("$__interval", "1m")
    )


def run_panel(panel: dict, *, window: timedelta = timedelta(days=30)) -> list[dict]:
    now = datetime.now(timezone.utc)
    queries = []
    for t in panel["targets"]:
        q = {k: v for k, v in t.items() if k != "hide"}
        for key in ("rawSql", "expr"):
            if key in q:
                q[key] = _interpolate(q[key])
        q["datasource"] = q.get("datasource") or panel["datasource"]
        q["intervalMs"] = 60000
        q["maxDataPoints"] = 1000
        queries.append(q)
    return ds_query(queries, now - window, now)


def ds_query(queries: list[dict], start: datetime, end: datetime, *, auth=True) -> list[dict]:
    r = _ds_request(queries, start, end, auth=auth)
    assert r.status_code == 200, f"/api/ds/query -> {r.status_code} {r.text[:300]}"
    frames: list[dict] = []
    for result in r.json()["results"].values():
        assert not result.get("error"), result["error"]
        frames.extend(result.get("frames", []))
    return frames


def _ds_request(queries: list[dict], start: datetime, end: datetime, *, auth=True) -> httpx.Response:
    body = {"queries": queries, "from": str(int(start.timestamp() * 1000)), "to": str(int(end.timestamp() * 1000))}
    return httpx.post(
        f"{grafana_url()}/api/ds/query", json=body, auth=admin_auth() if auth else None, timeout=60
    )


def raw_sql(sql: str, *, auth=True) -> httpx.Response:
    now = datetime.now(timezone.utc)
    query = {
        "refId": "A",
        "datasource": {"type": "grafana-postgresql-datasource", "uid": "eval-db"},
        "rawQuery": True,
        "editorMode": "code",
        "format": "table",
        "rawSql": sql,
    }
    return _ds_request([query], now - timedelta(days=1), now, auth=auth)


def raw_sql_error(sql: str) -> str:
    r = raw_sql(sql)
    if r.status_code != 200:
        return r.text
    errors = [res["error"] for res in r.json()["results"].values() if res.get("error")]
    assert errors, f"query unexpectedly succeeded: {sql}"
    return " ".join(errors)


def datasource_health(uid: str = "eval-db") -> httpx.Response:
    return admin_get(f"/api/datasources/uid/{uid}/health")


def frame_columns(frame: dict) -> dict[str, list]:
    names = [f["name"] for f in frame["schema"]["fields"]]
    values = frame["data"]["values"]
    return dict(zip(names, values))


def frame_rows(frames: list[dict]) -> list[dict]:
    rows: list[dict] = []
    for frame in frames:
        cols = frame_columns(frame)
        labels = [f.get("labels") or {} for f in frame["schema"]["fields"]]
        n = len(next(iter(cols.values()), []))
        for i in range(n):
            row = {k: v[i] for k, v in cols.items()}
            row["_labels"] = {k: v for lab in labels for k, v in lab.items()}
            row["_frame"] = frame["schema"].get("name", "")
            rows.append(row)
    return rows


def series_names(frames: list[dict]) -> set[str]:
    names: set[str] = set()
    for frame in frames:
        fields = frame["schema"]["fields"]
        if frame["schema"].get("name"):
            names.add(frame["schema"]["name"])
        for f in fields:
            for v in (f.get("labels") or {}).values():
                names.add(v)
            if f.get("config", {}).get("displayNameFromDS"):
                names.add(f["config"]["displayNameFromDS"])
            if f["name"] not in ("time", "Time", "ts", "day", "Value"):
                names.add(f["name"])
        cols = frame_columns(frame)
        for key in ("metric", "feature", "judge", "criterion", "arm", "labeler_pseudonym"):
            for v in cols.get(key, []):
                names.add(str(v))
    return names


def numbers_for(frames: list[dict], series: str) -> list[float]:
    out: list[float] = []
    for frame in frames:
        fields = frame["schema"]["fields"]
        cols = frame_columns(frame)
        for idx, f in enumerate(fields):
            tags = set((f.get("labels") or {}).values()) | {f.get("config", {}).get("displayNameFromDS", "")}
            tags |= {frame["schema"].get("name", ""), f["name"]}
            if series in tags and f["type"] in ("number",):
                out.extend(v for v in frame["data"]["values"][idx] if v is not None)
        for key in ("metric", "feature", "judge", "criterion", "arm", "labeler_pseudonym"):
            if key in cols and series in [str(v) for v in cols[key]]:
                for i, v in enumerate(cols[key]):
                    if str(v) != series:
                        continue
                    for name, col in cols.items():
                        if name != key and isinstance(col[i], (int, float)) and not isinstance(col[i], bool):
                            out.append(col[i])
    return out


def points_for(frames: list[dict], series: str) -> int:
    for frame in frames:
        for idx, f in enumerate(frame["schema"]["fields"]):
            if f["type"] == "number" and series in (f.get("labels") or {}).values():
                return sum(1 for v in frame["data"]["values"][idx] if v is not None)
    return len(numbers_for(frames, series))


def has_value(frames: list[dict], series: str, expected: float, tol: float = 1e-6) -> bool:
    return any(abs(v - expected) <= tol for v in numbers_for(frames, series))


@dataclass
class SeededViews:
    originals: dict[str, str] = field(default_factory=dict)

    def replace(self, view: str, rows: list[dict]) -> None:
        cols = VIEW_TYPES[view]
        if view not in self.originals:
            out = psql(f"SELECT pg_get_viewdef('eval_dash.{view}'::regclass, true)").stdout.strip()
            assert out, f"eval_dash.{view} does not exist in {EVAL_DB}"
            self.originals[view] = out
        if rows:
            tuples = ", ".join(
                "(" + ", ".join(_lit(r.get(c)) for c, _ in cols) + ")" for r in rows
            )
            body = f"SELECT * FROM (VALUES {tuples}) AS v({', '.join(c for c, _ in cols)})"
        else:
            body = "SELECT " + ", ".join(f"NULL::{t} AS {c}" for c, t in cols) + " WHERE false"
        casts = ", ".join(f"{c}::{t} AS {c}" for c, t in cols)
        psql(f"CREATE OR REPLACE VIEW eval_dash.{view} AS SELECT {casts} FROM ({body}) AS f")

    def restore(self) -> None:
        for view, definition in self.originals.items():
            psql(f"CREATE OR REPLACE VIEW eval_dash.{view} AS {definition}")
        self.originals.clear()


def _lit(v) -> str:
    if v is None:
        return "NULL"
    if isinstance(v, datetime):
        return "'" + v.astimezone(timezone.utc).isoformat() + "'"
    if isinstance(v, (int, float)):
        return repr(v)
    return "'" + str(v).replace("'", "''") + "'"


def psql(sql: str, *, db: str = EVAL_DB, check: bool = True):
    return docker(
        "exec", stack.postgres_container(), "psql", "-U", "postgres", "-d", db,
        "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        check=check,
    )  # fmt: skip


def eval_db_exists() -> bool:
    out = psql(f"SELECT 1 FROM pg_database WHERE datname = '{EVAL_DB}'", db="postgres").stdout
    return out.strip() == "1"


def rename_eval_db(to: str) -> None:
    src = EVAL_DB if to != EVAL_DB else "eval_db_hidden"
    psql(
        f"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '{src}'",
        db="postgres",
    )
    psql(f'ALTER DATABASE "{src}" RENAME TO "{to}"', db="postgres")


def day(offset: int = 0) -> datetime:
    d = datetime.now(timezone.utc).replace(hour=0, minute=0, second=0, microsecond=0)
    return d - timedelta(days=offset)


def hour_ago(hours: float) -> datetime:
    return datetime.now(timezone.utc) - timedelta(hours=hours)


class MetricsFixture:
    def __init__(self) -> None:
        self.lines: dict[str, float] = {}
        self._server: http.server.ThreadingHTTPServer | None = None

    def set(self, name: str, labels: dict[str, str], value: float) -> None:
        key = name + "{" + ",".join(f'{k}="{v}"' for k, v in sorted(labels.items())) + "}"
        self.lines[key] = value

    def set_histogram(self, name: str, labels: dict[str, str], observations: list[float]) -> None:
        buckets = (0.05, 0.1, 0.2, 0.4, 0.8, 1.0, 1.6, 3.2, float("inf"))
        for b in buckets:
            le = "+Inf" if b == float("inf") else repr(b)
            self.set(f"{name}_bucket", {**labels, "le": le}, float(sum(1 for o in observations if o <= b)))
        self.set(f"{name}_count", labels, float(len(observations)))
        self.set(f"{name}_sum", labels, float(sum(observations)))

    def render(self) -> bytes:
        return ("\n".join(f"{k} {v}" for k, v in self.lines.items()) + "\n").encode()

    def start(self) -> None:
        fixture = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):  # noqa: N802
                body = fixture.render()
                self.send_response(200)
                self.send_header("Content-Type", "text/plain; version=0.0.4")
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *args):
                return

        self._server = http.server.ThreadingHTTPServer(("0.0.0.0", FIXTURE_PORT), Handler)
        threading.Thread(target=self._server.serve_forever, daemon=True).start()

    def stop(self) -> None:
        if self._server:
            self._server.shutdown()
            self._server.server_close()
            self._server = None


def purge_fixture_series() -> None:
    r = httpx.post(
        f"{prometheus_url()}/api/v1/admin/tsdb/delete_series",
        params={"match[]": '{job="eval-fixture"}'},
        timeout=30,
    )
    assert r.status_code == 204, (r.status_code, r.text[:200])
    httpx.post(f"{prometheus_url()}/api/v1/admin/tsdb/clean_tombstones", timeout=60)


def wait_prometheus_sees(metric: str, timeout_s: float = 60.0) -> None:
    deadline = time.monotonic() + timeout_s
    while time.monotonic() < deadline:
        r = httpx.get(f"{prometheus_url()}/api/v1/query", params={"query": metric}, timeout=10)
        if r.status_code == 200 and r.json()["data"]["result"]:
            return
        time.sleep(2)
    raise AssertionError(f"prometheus never scraped {metric} from the fixture target")


def seed_load_rows(rows: int = LOAD_ROWS) -> None:
    psql(
        "CREATE OR REPLACE VIEW eval_dash.l1_pass_rate AS SELECT "
        "(now() - (g % 43200) * interval '1 minute')::timestamptz AS ts, "
        "('f' || (g % 5))::text AS feature, 'one_match'::text AS scenario, "
        "(g % 10)::bigint AS passed, 10::bigint AS total "
        f"FROM generate_series(1, {rows}) AS g"
    )


def is_red(css_color: str) -> bool:
    m = re.findall(r"[\d.]+", css_color)
    if len(m) < 3:
        return False
    r, g, b = (float(x) for x in m[:3])
    return r > 200 and g < 110 and b < 110


def pretty(obj) -> str:
    return json.dumps(obj, default=str)[:400]
