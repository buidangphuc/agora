import contextlib
import json
import re
import subprocess
import time
import urllib.error
import urllib.request
import uuid
from base64 import b64encode
from datetime import datetime, timedelta, timezone
from pathlib import Path

import pytest
from test_llm_eval_dashboards_files import DASH_DIR, panels

REPO = Path(__file__).resolve().parents[3]
MIGRATIONS = REPO / "contexts/ai/migrations/eval"
BOOTSTRAP = REPO / "infra/compose/postgres-init"
DATASOURCES = DASH_DIR.parents[1] / "datasources"
POSTGRES_IMAGE = "postgres:16-alpine@sha256:f2f98726820d0342055351c6e9d36e705f5bfffb3dd53ff556325114b08afb6d"
PROMETHEUS_IMAGE = "prom/prometheus:v2.55.1@sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3"
GRAFANA_IMAGE = "grafana/grafana:11.0.0@sha256:0dc5a246ab16bb2c38a349fb588174e832b4c6c2db0981d0c3e6cd774ba66a54"
EVAL_RO_PASSWORD = "eval_ro_local"
BUSINESS_AND_GUARDRAIL = ("Card click rate", "Add-to-cart rate", "Error rate", "P95 latency", "Token cost")

VIEW_TYPES = {
    "l1_pass_rate": "ts:timestamptz feature:text scenario:text passed:bigint total:bigint",
    "judge_pass_rate": "ts:timestamptz judge:text criterion:text passed:bigint total:bigint",
    "judge_human_agreement": "ts:timestamptz judge:text fail_precision:float8 fail_recall:float8 n_traces:bigint",
    "labeler_reliability": "ts:timestamptz labeler_pseudonym:text gold_accuracy:float8 "
    "self_consistency:float8 kappa:float8 n_labels:int weight:float8",
    "ab_arm_metrics": "arm:text day:date replies:bigint card_click_rate:float8 add_to_cart_rate:float8 "
    "error_rate:float8 p95_latency_ms:float8 token_cost:float8",
}


def docker(*args, stdin=None, check=True):
    result = subprocess.run(["docker", *args], input=stdin, capture_output=True, text=True, timeout=240, check=False)
    if check:
        assert result.returncode == 0, result.stdout + result.stderr
    return result


class Postgres:
    def __init__(self, container, network):
        self.container = container
        self.network = network

    def psql(self, sql, *, user="postgres", db="eval_db"):
        out = docker(
            "exec",
            "-i",
            self.container,
            "psql",
            "-U",
            user,
            "-d",
            db,
            "-v",
            "ON_ERROR_STOP=1",
            "-qAt",
            stdin=sql,
        )
        return out.stdout.strip()

    def bootstrap(self, **env):
        settings = [x for k, v in {"POSTGRES_USER": "postgres", **env}.items() for x in ("-e", f"{k}={v}")]
        for script in sorted(BOOTSTRAP.glob("*.sh")):
            docker("exec", *settings, self.container, "sh", f"/docker-entrypoint-initdb.d/{script.name}")

    def logs_in(self, user, password):
        command = ["psql", "-h", "postgres", "-U", user, "-d", "eval_db", "-qAtc", "SELECT current_user"]
        result = docker("exec", "-e", f"PGPASSWORD={password}", self.container, *command, check=False)
        assert result.returncode == 0 or "password authentication failed" in result.stderr, result.stderr
        return result.stdout.strip() == user

    def seed(self, view, rows):
        columns = [c.split(":") for c in VIEW_TYPES[view].split()]
        if rows:
            values = ", ".join("(" + ", ".join(literal(r.get(c)) for c, _ in columns) + ")" for r in rows)
            source = f"(VALUES {values}) AS f({', '.join(c for c, _ in columns)})"
        else:
            source = "(SELECT " + ", ".join(f"NULL::{t} AS {c}" for c, t in columns) + " WHERE false) AS f"
        casts = ", ".join(f"{c}::{t} AS {c}" for c, t in columns)
        self.psql(f"CREATE OR REPLACE VIEW eval_dash.{view} AS SELECT {casts} FROM {source}")


def literal(value):
    if value is None:
        return "NULL"
    if isinstance(value, datetime):
        return f"'{value.isoformat()}'"
    if isinstance(value, str):
        return "'" + value.replace("'", "''") + "'"
    return repr(value)


def day(ago=0):
    return datetime.now(timezone.utc).replace(hour=0, minute=0, second=0, microsecond=0) - timedelta(days=ago)


@contextlib.contextmanager
def bootstrapped_postgres():
    name = f"dashq-pg-{uuid.uuid4().hex[:8]}"
    docker("network", "create", name)
    try:
        docker(
            "run",
            "-d",
            "--rm",
            "--name",
            name,
            "--network",
            name,
            "--network-alias",
            "postgres",
            "-e",
            "POSTGRES_PASSWORD=postgres",
            "-v",
            f"{BOOTSTRAP}:/docker-entrypoint-initdb.d:ro",
            POSTGRES_IMAGE,
        )
        deadline = time.monotonic() + 90
        while docker("exec", name, "pg_isready", "-h", "127.0.0.1", check=False).returncode != 0:
            assert time.monotonic() < deadline, "postgres never became ready"
            time.sleep(1)
        yield Postgres(name, name)
    finally:
        docker("rm", "-fv", name, check=False)
        docker("network", "rm", name, check=False)


@pytest.fixture(scope="module")
def postgres():
    with bootstrapped_postgres() as pg:
        migrations = sorted(MIGRATIONS.glob("*.up.sql"))
        assert migrations
        for migration in migrations:
            pg.psql(migration.read_text(), user="eval_migrator")
        yield pg


def test_the_read_only_role_logs_in_with_the_configured_password():
    with bootstrapped_postgres() as pg:
        assert pg.logs_in("eval_ro", EVAL_RO_PASSWORD)
        assert not pg.logs_in("eval_ro", "s3cret")
        previous = EVAL_RO_PASSWORD
        for password in ("s3cret", """it's "quoted" $HOME \\ :'app' ; --""", "''", "end'"):
            pg.bootstrap(EVAL_RO_PASSWORD=password)
            assert pg.logs_in("eval_ro", password)
            assert not pg.logs_in("eval_ro", previous)
            previous = password
        pg.bootstrap(EVAL_RO_PASSWORD="")
        assert pg.logs_in("eval_ro", EVAL_RO_PASSWORD)
        assert not pg.logs_in("eval_ro", previous)


def dashboard_panel(uid, title):
    body = json.loads((DASH_DIR / f"{uid}.json").read_text())
    (found,) = [p for p in panels(body) if p.get("title") == title]
    return found


def expand_macros(sql):
    start = (day(29)).isoformat()
    end = (day() + timedelta(days=1)).isoformat()
    sql = re.sub(r"\$__timeFilter\(([\w.]+)\)", rf"\1 BETWEEN '{start}' AND '{end}'", sql)
    return re.sub(
        r"\$__timeGroupAlias\((\w+),\s*'1d'\)",
        r'floor(extract(epoch from \1) / 86400) * 86400 AS "time"',
        sql,
    )


def query(postgres, uid, title):
    rows = []
    for target in dashboard_panel(uid, title)["targets"]:
        sql = expand_macros(target["rawSql"])
        out = postgres.psql(f"SELECT coalesce(json_agg(q), '[]') FROM ({sql}) AS q", user="eval_ro")
        rows.extend(json.loads(out))
    return rows


def series(rows, column, key="metric"):
    out = {}
    for row in rows:
        if column in row:
            out.setdefault(row[key], []).append(row[column])
    return out


def test_l1_pass_rate_is_one_point_per_feature_and_day(postgres):
    postgres.seed(
        "l1_pass_rate",
        [
            {"ts": day(2), "feature": "price", "scenario": "one_match", "passed": 4, "total": 5},
            {"ts": day(2), "feature": "price", "scenario": "no_match", "passed": 5, "total": 5},
            {"ts": day(1), "feature": "price", "scenario": "one_match", "passed": 10, "total": 10},
        ],
    )
    rows = query(postgres, "l1-pass-rate", "L1 pass rate per feature")
    assert series(rows, "pass_rate") == {"price": [0.9, 1.0]}
    assert [(r["passed"], r["total"]) for r in rows] == [(9, 10), (10, 10)]


@pytest.mark.parametrize("days_ago", [None, 60])
def test_an_empty_window_returns_no_row(postgres, days_ago):
    run = {"feature": "price", "scenario": "one_match", "passed": 4, "total": 5}
    postgres.seed("l1_pass_rate", [] if days_ago is None else [{"ts": day(days_ago), **run}])
    titles = [p["title"] for p in panels(json.loads((DASH_DIR / "l1-pass-rate.json").read_text())) if p.get("targets")]
    assert titles
    assert {title: query(postgres, "l1-pass-rate", title) for title in titles} == {title: [] for title in titles}


def test_judge_pass_rate_is_a_series_per_criterion(postgres):
    row = {"ts": day(2), "judge": "groundedness", "criterion": "grounding"}
    postgres.seed("judge_pass_rate", [{**row, "passed": 1, "total": 2}, {**row, "passed": 2, "total": 2}])
    rows = query(postgres, "judge-pass-rate", "Judge pass rate per criterion")
    assert series(rows, "pass_rate") == {"grounding": [0.75]}


def test_judge_alignment_panels_show_precision_recall_and_trace_count(postgres):
    postgres.seed(
        "judge_human_agreement",
        [{"ts": day(1), "judge": "groundedness", "fail_precision": 0.8, "fail_recall": 0.6, "n_traces": 50}],
    )
    precision = query(postgres, "judge-human-alignment", "Fail precision per judge")
    recall = query(postgres, "judge-human-alignment", "Fail recall per judge")
    (table,) = query(postgres, "judge-human-alignment", "Compared traces per judge")
    assert series(precision, "fail_precision") == {"groundedness": [0.8]}
    assert series(recall, "fail_recall") == {"groundedness": [0.6]}
    assert (table["judge"], table["n_traces"]) == ("groundedness", 50)


def test_a_judge_with_few_traces_is_marked_low_sample(postgres):
    row = {"ts": day(1), "fail_precision": 0.8, "fail_recall": 0.6}
    traces = {"groundedness": 5, "relevance": 50, "tone": 20}
    postgres.seed("judge_human_agreement", [{**row, "judge": judge, "n_traces": n} for judge, n in traces.items()])
    rows = query(postgres, "judge-human-alignment", "Compared traces per judge")
    assert {r["judge"]: r["sample"] for r in rows} == {"groundedness": "low sample", "relevance": "", "tone": ""}


def test_labeler_reliability_table_has_the_latest_row_per_pseudonym(postgres):
    latest = {"gold_accuracy": 0.95, "self_consistency": 0.9, "kappa": 0.71, "weight": 1.0, "n_labels": 40}
    older = {"gold_accuracy": 0.5, "self_consistency": 0.5, "kappa": 0.1, "weight": 0.2, "n_labels": 10}
    postgres.seed(
        "labeler_reliability",
        [
            {"ts": day(3), "labeler_pseudonym": "lbl-7f3a", **older},
            {"ts": day(1), "labeler_pseudonym": "lbl-7f3a", **latest},
        ],
    )
    rows = query(postgres, "labeler-reliability", "Reliability per labeller")
    assert rows == [{"labeler_pseudonym": "lbl-7f3a", **latest}]


def seed_arms(postgres, **arms):
    base = {
        "card_click_rate": 0.2,
        "add_to_cart_rate": 0.1,
        "error_rate": 0.01,
        "p95_latency_ms": 100.0,
        "token_cost": 1.0,
    }
    postgres.seed(
        "ab_arm_metrics",
        [{"day": day(), "arm": arm, "replies": 100, **base, **values} for arm, values in arms.items()],
    )


@pytest.mark.parametrize("arms", [("control", "candidate"), ("control",)])
def test_ab_panels_show_exactly_the_arms_in_the_data(postgres, arms):
    seed_arms(postgres, **{arm: {} for arm in arms})
    for title in BUSINESS_AND_GUARDRAIL:
        assert {r["metric"] for r in query(postgres, "ab-arms", title)} == set(arms), title


@pytest.mark.parametrize("p95, breach", [(130.0, 1), (115.0, 0)])
def test_p95_panel_flags_an_arm_more_than_a_fifth_slower_than_control(postgres, p95, breach):
    seed_arms(postgres, control={}, candidate={"p95_latency_ms": p95})
    rows = query(postgres, "ab-arms", "P95 latency")
    assert series(rows, "breach") == {"control": [0], "candidate": [breach]}


@pytest.mark.parametrize(
    "title, column", [("P95 latency", "p95_latency_ms"), ("Token cost", "token_cost")]
)
def test_an_unmeasured_figure_is_no_data_and_not_zero(postgres, title, column):
    seed_arms(postgres, control={}, candidate={column: None})
    rows = query(postgres, "ab-arms", title)
    assert {row["metric"] for row in rows} == {"control"}


def test_an_arm_with_zero_replies_has_no_rate(postgres):
    seed_arms(postgres, control={}, candidate={"replies": 0})
    rows = query(postgres, "ab-arms", "Card click rate")
    assert series(rows, "card_click_rate") == {"control": [0.2]}


def test_card_click_gain_is_shown_beside_a_latency_breach(postgres):
    seed_arms(postgres, control={}, candidate={"card_click_rate": 0.3, "p95_latency_ms": 130.0})
    rows = query(postgres, "ab-arms", "Card click rate")
    assert series(rows, "card_click_rate") == {"candidate": [0.3], "control": [0.2]}


def guard_series(feature, mode, **outcomes):
    return [
        {
            "series": f'eval_guard_decisions_total{{feature="{feature}",mode="{mode}",outcome="{outcome}"}}',
            "values": f"0+{count}x20",
        }
        for outcome, count in outcomes.items()
    ]


def assert_promql(tmp_path, title, input_series, expected):
    (target,) = dashboard_panel("inline-guard", title)["targets"]
    test = {
        "evaluation_interval": "1m",
        "tests": [
            {
                "interval": "1m",
                "input_series": input_series,
                "promql_expr_test": [
                    {
                        "expr": f"round({target['expr']}, 0.000001)",
                        "eval_time": "15m",
                        "exp_samples": [
                            {"labels": f'{{feature="{feature}"}}', "value": value}
                            for feature, value in expected.items()
                        ],
                    }
                ],
            }
        ],
    }
    tmp_path.chmod(0o755)
    (tmp_path / "panel.yml").write_text(json.dumps(test))
    docker(
        "run",
        "--rm",
        "-v",
        f"{tmp_path}:/t:ro",
        "--entrypoint",
        "promtool",
        PROMETHEUS_IMAGE,
        "test",
        "rules",
        "/t/panel.yml",
    )


HOLD_PRICE = guard_series("price", "hold", fail=6, safe_answer=4, **{"pass": 90})
FLAG_GENERAL = guard_series("general", "flag", fail=5, guard_error=1, **{"pass": 44})


@pytest.mark.parametrize(
    "title, expected",
    [
        ("Fail rate", {"price": 0.06, "general": 0.1}),
        ("Safe answer rate", {"price": 0.04}),
        ("Guard error rate", {"general": 0.02}),
    ],
)
def test_guard_outcome_panels_rate_each_feature_in_every_mode(tmp_path, title, expected):
    assert_promql(tmp_path, title, HOLD_PRICE + FLAG_GENERAL, expected)


GUARD_PANELS = [
    panel["title"] for panel in panels(json.loads((DASH_DIR / "inline-guard.json").read_text())) if panel.get("targets")
]
IDLE_PRICE = [{**item, "values": "6x20"} for item in HOLD_PRICE]


@pytest.mark.parametrize(
    "title, input_series", [*((title, []) for title in GUARD_PANELS), ("Fail rate", IDLE_PRICE)]
)
def test_guard_panels_are_empty_without_decisions(tmp_path, title, input_series):
    assert_promql(tmp_path, title, input_series, {})


def guard_buckets(feature, mode, **cumulative):
    return [
        {
            "series": f'eval_guard_duration_seconds_bucket{{feature="{feature}",mode="{mode}",le="{bound}"}}',
            "values": f"0+{count}x20",
        }
        for bound, count in cumulative.items()
    ]


def test_guard_p95_panel_rates_hold_features_only(tmp_path):
    slow_hold = guard_buckets("price", "hold", **{"0.25": 0, "0.5": 0, "1.0": 100, "+Inf": 100})
    fast_flag = guard_buckets("general", "flag", **{"0.25": 0, "0.5": 100, "1.0": 100, "+Inf": 100})
    title = "Guard p95 latency (hold features, budget 0.8 s)"
    assert_promql(tmp_path, title, slow_hold + fast_flag, {"price": 0.975})


def datasource_health(postgres, password):
    name = f"dashq-gf-{uuid.uuid4().hex[:8]}"
    try:
        docker(
            "run",
            "-d",
            "--rm",
            "--name",
            name,
            "--network",
            postgres.network,
            "-p",
            "127.0.0.1::3000",
            "-e",
            f"GRAFANA_EVAL_DB_PASSWORD={password}",
            "-v",
            f"{DATASOURCES}:/etc/grafana/provisioning/datasources:ro",
            GRAFANA_IMAGE,
        )
        base = "http://" + docker("port", name, "3000/tcp").stdout.splitlines()[0]
        request = urllib.request.Request(
            f"{base}/api/datasources/uid/eval-db/health",
            headers={"Authorization": "Basic " + b64encode(b"admin:admin").decode()},
        )
        deadline = time.monotonic() + 120
        while True:
            try:
                with urllib.request.urlopen(request, timeout=15) as response:
                    return response.status, response.read().decode()
            except urllib.error.HTTPError as error:
                return error.code, error.read().decode()
            except OSError:
                assert time.monotonic() < deadline, docker("logs", name, check=False).stdout[-2000:]
                time.sleep(2)
    finally:
        docker("rm", "-fv", name, check=False)


def test_evaldb_health_check_reports_a_wrong_password(postgres):
    status, body = datasource_health(postgres, EVAL_RO_PASSWORD)
    assert status == 200, body
    status, body = datasource_health(postgres, "wrong")
    assert status != 200, body
    assert "authentication" in body.lower(), body
