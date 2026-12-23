import copy
import json
import subprocess
import sys
from pathlib import Path

import pytest

SCRIPT = Path(__file__).resolve().parent.parent / "check_dashboards.py"

DASHBOARDS = {
    "l1-pass-rate": ("eval_dash.l1_pass_rate", "ts"),
    "judge-pass-rate": ("eval_dash.judge_pass_rate", "ts"),
    "judge-human-alignment": ("eval_dash.judge_human_agreement", "ts"),
    "labeler-reliability": ("eval_dash.labeler_reliability", "ts"),
    "ab-arms": ("eval_dash.ab_arm_metrics", "day"),
}

DATASOURCES_YML = """apiVersion: 1

datasources:
  - name: Prometheus
    type: prometheus
    uid: prometheus
    access: proxy
    url: http://prometheus:9090
    isDefault: true
  - name: EvalDB
    type: postgres
    uid: eval-db
    access: proxy
    url: postgres:5432
    user: eval_ro
    jsonData:
      database: eval_db
      sslmode: disable
      timeout: 10
      maxOpenConns: 5
    secureJsonData:
      password: $__env{GRAFANA_EVAL_DB_PASSWORD}
"""


def pg_panel(title, relation, time_col, columns="ts AS time, passed, total"):
    return {
        "title": title,
        "type": "timeseries",
        "datasource": {"type": "postgres", "uid": "eval-db"},
        "targets": [
            {
                "refId": "A",
                "datasource": {"type": "postgres", "uid": "eval-db"},
                "format": "time_series",
                "rawQuery": True,
                "rawSql": f"SELECT {columns} FROM {relation} WHERE $__timeFilter({time_col})",
            }
        ],
    }


def prom_panel(title):
    return {
        "title": title,
        "type": "timeseries",
        "datasource": {"type": "prometheus", "uid": "prometheus"},
        "targets": [
            {
                "refId": "A",
                "datasource": {"type": "prometheus", "uid": "prometheus"},
                "expr": "sum by (feature) (rate(eval_guard_decisions_total[5m]))",
            }
        ],
    }


def dashboard(uid, panel):
    return {
        "uid": uid,
        "title": uid,
        "refresh": "1m",
        "time": {"from": "now-6h" if uid == "inline-guard" else "now-30d", "to": "now"},
        "panels": [panel],
    }


def good_dashboards():
    out = {}
    for uid, (relation, col) in DASHBOARDS.items():
        out[uid] = dashboard(uid, pg_panel(f"{uid} panel", relation, col))
    out["inline-guard"] = dashboard("inline-guard", prom_panel("Guard outcomes"))
    out["l1-pass-rate"]["panels"][0]["options"] = {"tooltip": {"mode": "multi", "fields": ["passed", "total"]}}
    return out


@pytest.fixture
def tree(tmp_path):
    dash_dir = tmp_path / "llm-eval"
    dash_dir.mkdir()
    for uid, body in good_dashboards().items():
        (dash_dir / f"{uid}.json").write_text(json.dumps(body))
    ds = tmp_path / "datasources.yml"
    ds.write_text(DATASOURCES_YML)
    return tmp_path


def run(tree):
    return subprocess.run(
        [
            sys.executable,
            str(SCRIPT),
            "--dashboards",
            str(tree / "llm-eval"),
            "--datasources",
            str(tree / "datasources.yml"),
        ],
        capture_output=True,
        text=True,
        timeout=60,
    )


def output(result):
    return result.stdout + result.stderr


def load(tree, uid):
    return json.loads((tree / "llm-eval" / f"{uid}.json").read_text())


def save(tree, uid, body, name=None):
    (tree / "llm-eval" / (name or f"{uid}.json")).write_text(json.dumps(body))


def test_baseline_valid_set_passes_gate(tree):
    result = run(tree)
    assert result.returncode == 0, output(result)


def test_unknown_datasource_fails_gate__scenario_unknown_datasource(tree):
    body = load(tree, "judge-pass-rate")
    body["panels"][0]["title"] = "Mystery panel"
    body["panels"][0]["datasource"] = {"type": "postgres", "uid": "unknown"}
    for target in body["panels"][0]["targets"]:
        target["datasource"] = {"type": "postgres", "uid": "unknown"}
    save(tree, "judge-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    assert "judge-pass-rate" in output(result)
    assert "Mystery panel" in output(result)


def test_unknown_datasource_on_target_only_fails_gate__scenario_unknown_datasource(tree):
    body = load(tree, "inline-guard")
    body["panels"][0]["targets"][0]["datasource"] = {"type": "prometheus", "uid": "unknown"}
    save(tree, "inline-guard", body)
    result = run(tree)
    assert result.returncode == 1
    assert "inline-guard" in output(result)
    assert "Guard outcomes" in output(result)


def test_invalid_json_fails_gate_naming_file__scenario_malformed_file(tree):
    (tree / "llm-eval" / "broken-file.json").write_text("{not json")
    result = run(tree)
    assert result.returncode == 1
    assert "broken-file.json" in output(result)


def test_missing_uid_fails_gate_naming_file__scenario_malformed_file(tree):
    body = load(tree, "ab-arms")
    del body["uid"]
    save(tree, "ab-arms", body)
    result = run(tree)
    assert result.returncode == 1
    assert "ab-arms.json" in output(result)


def test_duplicate_uid_fails_gate_naming_file__scenario_malformed_file(tree):
    body = load(tree, "ab-arms")
    body["uid"] = "l1-pass-rate"
    save(tree, "ab-arms", body, name="duplicate-of-l1.json")
    result = run(tree)
    assert result.returncode == 1
    assert "duplicate-of-l1.json" in output(result)


@pytest.mark.parametrize(
    "sql",
    [
        "SELECT * FROM public.labels WHERE $__timeFilter(ts)",
        "SELECT ts AS time, passed FROM l1_pass_rate WHERE $__timeFilter(ts)",
        "SELECT ts AS time, passed FROM other_schema.l1_pass_rate WHERE $__timeFilter(ts)",
        "SELECT a.passed FROM eval_dash.l1_pass_rate a JOIN public.labels b ON true WHERE $__timeFilter(a.ts)",
    ],
)
def test_relation_outside_eval_dash_fails_gate__scenario_views_only(tree, sql):
    body = load(tree, "l1-pass-rate")
    body["panels"][0]["targets"][0]["rawSql"] = sql
    save(tree, "l1-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    assert "l1-pass-rate" in output(result)


def test_query_without_time_filter_fails_gate__scenario_views_only(tree):
    body = load(tree, "l1-pass-rate")
    body["panels"][0]["targets"][0]["rawSql"] = "SELECT ts AS time, passed, total FROM eval_dash.l1_pass_rate"
    save(tree, "l1-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    assert "l1-pass-rate" in output(result)


def test_eval_dash_views_with_time_filter_pass__scenario_views_only(tree):
    body = load(tree, "ab-arms")
    body["panels"][0]["targets"][0]["rawSql"] = (
        "SELECT day AS time, arm AS metric, card_click_rate FROM eval_dash.ab_arm_metrics "
        "WHERE $__timeFilter(day) ORDER BY 1"
    )
    save(tree, "ab-arms", body)
    result = run(tree)
    assert result.returncode == 0, output(result)


@pytest.mark.parametrize("column", ["labeler_id", "user_id", "email", "trace_id"])
def test_identity_column_in_query_fails_gate__scenario_identity_columns(tree, column):
    body = load(tree, "labeler-reliability")
    body["panels"][0]["targets"][0]["rawSql"] = (
        f"SELECT ts AS time, labeler_pseudonym, {column} FROM eval_dash.labeler_reliability "
        "WHERE $__timeFilter(ts)"
    )
    save(tree, "labeler-reliability", body)
    result = run(tree)
    assert result.returncode == 1
    assert "labeler-reliability" in output(result)
    assert column in output(result)


@pytest.mark.parametrize("column", ["labeler_id", "user_id", "email", "trace_id"])
def test_identity_column_in_column_mapping_fails_gate__scenario_identity_columns(tree, column):
    body = load(tree, "labeler-reliability")
    body["panels"][0]["transformations"] = [
        {"id": "organize", "options": {"renameByName": {column: "Who"}}}
    ]
    save(tree, "labeler-reliability", body)
    result = run(tree)
    assert result.returncode == 1
    assert "labeler-reliability" in output(result)
    assert column in output(result)


def test_pseudonym_columns_pass_gate__scenario_identity_columns(tree):
    body = load(tree, "labeler-reliability")
    body["panels"][0]["targets"][0]["rawSql"] = (
        "SELECT ts AS time, labeler_pseudonym, gold_accuracy, self_consistency, kappa, n_labels, weight "
        "FROM eval_dash.labeler_reliability WHERE $__timeFilter(ts)"
    )
    save(tree, "labeler-reliability", body)
    result = run(tree)
    assert result.returncode == 0, output(result)


def test_ab_arms_prometheus_target_fails_gate__scenario_guardrails_same_view(tree):
    body = load(tree, "ab-arms")
    body["panels"].append(prom_panel("Error rate from Prometheus"))
    save(tree, "ab-arms", body)
    result = run(tree)
    assert result.returncode == 1
    assert "ab-arms" in output(result)


def test_ab_arms_prometheus_target_inside_postgres_panel_fails_gate__scenario_guardrails_same_view(tree):
    body = load(tree, "ab-arms")
    body["panels"][0]["targets"].append(
        {
            "refId": "B",
            "datasource": {"type": "prometheus", "uid": "prometheus"},
            "expr": "sum by (arm) (eval_assistant_replies_total)",
        }
    )
    save(tree, "ab-arms", body)
    result = run(tree)
    assert result.returncode == 1
    assert "ab-arms" in output(result)


def test_prometheus_allowed_on_inline_guard__scenario_guardrails_same_view(tree):
    result = run(tree)
    assert result.returncode == 0, output(result)


def test_inline_guard_wrong_range_fails_gate__scenario_default_ranges(tree):
    body = load(tree, "inline-guard")
    body["time"]["from"] = "now-30d"
    save(tree, "inline-guard", body)
    result = run(tree)
    assert result.returncode == 1
    assert "inline-guard" in output(result)


@pytest.mark.parametrize("uid", list(DASHBOARDS))
def test_postgres_dashboard_wrong_range_fails_gate__scenario_default_ranges(tree, uid):
    body = load(tree, uid)
    body["time"]["from"] = "now-6h"
    save(tree, uid, body)
    result = run(tree)
    assert result.returncode == 1
    assert uid in output(result)


@pytest.mark.parametrize("uid", list(DASHBOARDS) + ["inline-guard"])
def test_missing_time_range_fails_gate__scenario_default_ranges(tree, uid):
    body = load(tree, uid)
    del body["time"]
    save(tree, uid, body)
    result = run(tree)
    assert result.returncode == 1
    assert uid in output(result)


@pytest.mark.parametrize("refresh", ["30s", "10s", "5s"])
def test_refresh_below_one_minute_fails_gate__scenario_refresh(tree, refresh):
    body = load(tree, "judge-human-alignment")
    body["refresh"] = refresh
    save(tree, "judge-human-alignment", body)
    result = run(tree)
    assert result.returncode == 1
    assert "judge-human-alignment" in output(result)


@pytest.mark.parametrize("refresh", ["1m", "5m", "1h"])
def test_refresh_of_one_minute_or_more_passes_gate__scenario_refresh(tree, refresh):
    body = load(tree, "judge-human-alignment")
    body["refresh"] = refresh
    save(tree, "judge-human-alignment", body)
    result = run(tree)
    assert result.returncode == 0, output(result)


def test_unknown_datasource_failure_names_offending_uid__scenario_unknown_datasource(tree):
    body = load(tree, "judge-pass-rate")
    body["panels"][0]["datasource"] = {"type": "postgres", "uid": "ghost-ds-77"}
    for target in body["panels"][0]["targets"]:
        target["datasource"] = {"type": "postgres", "uid": "ghost-ds-77"}
    save(tree, "judge-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    assert "ghost-ds-77" in output(result)


def test_unknown_datasource_on_target_only_names_offending_uid__scenario_unknown_datasource(tree):
    body = load(tree, "inline-guard")
    body["panels"][0]["targets"][0]["datasource"] = {"type": "prometheus", "uid": "ghost-ds-78"}
    save(tree, "inline-guard", body)
    result = run(tree)
    assert result.returncode == 1
    assert "ghost-ds-78" in output(result)


@pytest.mark.parametrize(
    "sql",
    [
        'SELECT * FROM "public"."labels" WHERE $__timeFilter(ts)',
        'SELECT * FROM "labels" WHERE $__timeFilter(ts)',
        'SELECT * FROM "eval_dash"."l1_pass_rate" a JOIN "public"."labels" b ON true WHERE $__timeFilter(a.ts)',
        "SELECT * FROM (SELECT * FROM public.labels) x WHERE $__timeFilter(ts)",
        "SELECT * FROM (SELECT * FROM labels) x WHERE $__timeFilter(ts)",
        "WITH x AS (SELECT * FROM public.labels) SELECT * FROM x WHERE $__timeFilter(ts)",
        "WITH x AS (SELECT * FROM eval_dash.l1_pass_rate WHERE $__timeFilter(ts)) SELECT * FROM public.labels",
    ],
)
def test_quoted_subquery_and_cte_relations_outside_eval_dash_fail_gate__scenario_views_only(tree, sql):
    body = load(tree, "l1-pass-rate")
    body["panels"][0]["targets"][0]["rawSql"] = sql
    save(tree, "l1-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    assert "l1-pass-rate" in output(result)


def test_quoted_eval_dash_relation_passes_gate__scenario_views_only(tree):
    body = load(tree, "l1-pass-rate")
    body["panels"][0]["targets"][0]["rawSql"] = (
        'SELECT ts AS time, passed, total FROM "eval_dash"."l1_pass_rate" WHERE $__timeFilter(ts)'
    )
    save(tree, "l1-pass-rate", body)
    result = run(tree)
    assert result.returncode == 0, output(result)


@pytest.mark.parametrize("uid", list(DASHBOARDS))
@pytest.mark.parametrize("column", ["labeler_id", "user_id", "email", "trace_id"])
def test_identity_column_in_query_fails_every_dashboard__scenario_identity_columns(tree, uid, column):
    relation, time_col = DASHBOARDS[uid]
    body = load(tree, uid)
    body["panels"][0]["targets"][0]["rawSql"] = (
        f"SELECT {time_col} AS time, {column} FROM {relation} WHERE $__timeFilter({time_col})"
    )
    save(tree, uid, body)
    result = run(tree)
    assert result.returncode == 1
    assert uid in output(result)
    assert column in output(result)


@pytest.mark.parametrize("uid", list(DASHBOARDS))
@pytest.mark.parametrize("column", ["labeler_id", "user_id", "email", "trace_id"])
def test_identity_column_in_column_mapping_fails_every_dashboard__scenario_identity_columns(tree, uid, column):
    body = load(tree, uid)
    body["panels"][0]["transformations"] = [
        {"id": "organize", "options": {"renameByName": {column: "Who"}}}
    ]
    save(tree, uid, body)
    result = run(tree)
    assert result.returncode == 1
    assert uid in output(result)
    assert column in output(result)


@pytest.mark.parametrize("column", ["labeler_id", "user_id", "email", "trace_id"])
def test_identity_column_in_inline_guard_transformation_fails_gate__scenario_identity_columns(tree, column):
    body = load(tree, "inline-guard")
    body["panels"][0]["transformations"] = [
        {"id": "organize", "options": {"renameByName": {column: "Who"}}}
    ]
    save(tree, "inline-guard", body)
    result = run(tree)
    assert result.returncode == 1
    assert "inline-guard" in output(result)
    assert column in output(result)


def set_datasources(tree, text):
    (tree / "datasources.yml").write_text(text)


@pytest.mark.parametrize(
    "old,new",
    [
        ("maxOpenConns: 5", "maxOpenConns: 50"),
        ("maxOpenConns: 5", "maxOpenConns: 4"),
        ("maxOpenConns: 5\n", ""),
        ("timeout: 10", "timeout: 60"),
        ("timeout: 10", "timeout: 9"),
        ("      timeout: 10\n", ""),
    ],
)
def test_eval_db_limits_off_spec_fail_gate__scenario_datasource_limits(tree, old, new):
    assert old in DATASOURCES_YML
    set_datasources(tree, DATASOURCES_YML.replace(old, new))
    result = run(tree)
    assert result.returncode == 1, output(result)
    assert "eval-db" in output(result)


def test_eval_db_limits_on_spec_pass_gate__scenario_datasource_limits(tree):
    result = run(tree)
    assert result.returncode == 0, output(result)


@pytest.mark.parametrize(
    "replacement",
    [
        "password: hunter2",
        "password: eval_ro",
        "password: ''",
        "password: $GRAFANA_EVAL_DB_PASSWORD",
        "password: $__env{OTHER_PASSWORD}",
    ],
)
def test_literal_or_wrong_password_fails_gate__scenario_password_not_in_repo(tree, replacement):
    old = "password: $__env{GRAFANA_EVAL_DB_PASSWORD}"
    assert old in DATASOURCES_YML
    set_datasources(tree, DATASOURCES_YML.replace(old, replacement))
    result = run(tree)
    assert result.returncode == 1, output(result)
    assert "eval-db" in output(result)


def test_literal_password_value_is_not_echoed__scenario_password_not_in_repo(tree):
    old = "password: $__env{GRAFANA_EVAL_DB_PASSWORD}"
    set_datasources(tree, DATASOURCES_YML.replace(old, "password: s3cr3t-literal-xyz"))
    result = run(tree)
    assert result.returncode == 1
    assert "s3cr3t-literal-xyz" not in output(result)


def test_plain_text_password_field_fails_gate__scenario_password_not_in_repo(tree):
    old = "    secureJsonData:\n      password: $__env{GRAFANA_EVAL_DB_PASSWORD}\n"
    assert old in DATASOURCES_YML
    set_datasources(tree, DATASOURCES_YML.replace(old, "    password: hunter2\n"))
    result = run(tree)
    assert result.returncode == 1, output(result)


def test_unknown_datasource_in_nested_row_panel_fails_gate__scenario_unknown_datasource(tree):
    body = load(tree, "judge-pass-rate")
    inner = body["panels"][0]
    inner["title"] = "Nested mystery"
    inner["datasource"] = {"type": "postgres", "uid": "ghost-nested-1"}
    for target in inner["targets"]:
        target["datasource"] = {"type": "postgres", "uid": "ghost-nested-1"}
    body["panels"] = [{"type": "row", "title": "Row A", "collapsed": False, "panels": [inner]}]
    save(tree, "judge-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1, output(result)
    assert "Nested mystery" in output(result)
    assert "ghost-nested-1" in output(result)


def test_non_view_relation_in_nested_row_panel_fails_gate__scenario_views_only(tree):
    body = load(tree, "judge-pass-rate")
    inner = pg_panel("Nested raw", "public.labels", "ts")
    body["panels"] = [{"type": "row", "title": "Row A", "collapsed": True, "panels": [inner]}]
    save(tree, "judge-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1, output(result)
    assert "Nested raw" in output(result)


def test_identity_column_in_nested_row_panel_fails_gate__scenario_identity_columns(tree):
    body = load(tree, "judge-pass-rate")
    inner = pg_panel("Nested identity", "eval_dash.judge_pass_rate", "ts", columns="ts AS time, labeler_id")
    body["panels"] = [{"type": "row", "title": "Row A", "collapsed": False, "panels": [inner]}]
    save(tree, "judge-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1, output(result)
    assert "Nested identity" in output(result)


def test_valid_nested_row_panel_passes_gate__scenario_views_only(tree):
    body = load(tree, "judge-pass-rate")
    inner = body["panels"][0]
    body["panels"] = [{"type": "row", "title": "Row A", "collapsed": False, "panels": [inner]}]
    save(tree, "judge-pass-rate", body)
    result = run(tree)
    assert result.returncode == 0, output(result)


def offending_lines(result, needle):
    return [line for line in output(result).splitlines() if needle in line]


def test_unknown_datasource_message_pairs_dashboard_panel_and_uid_on_one_line__scenario_unknown_datasource(tree):
    body = load(tree, "judge-pass-rate")
    body["panels"][0]["title"] = "Pair panel"
    body["panels"][0]["datasource"] = {"type": "postgres", "uid": "ghost-pair-1"}
    for target in body["panels"][0]["targets"]:
        target["datasource"] = {"type": "postgres", "uid": "ghost-pair-1"}
    save(tree, "judge-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    lines = offending_lines(result, "ghost-pair-1")
    assert lines
    assert any("judge-pass-rate" in l and "Pair panel" in l for l in lines), lines


def test_unknown_target_datasource_message_pairs_dashboard_panel_and_uid_on_one_line__scenario_unknown_datasource(tree):
    body = load(tree, "inline-guard")
    body["panels"][0]["targets"][0]["datasource"] = {"type": "prometheus", "uid": "ghost-pair-2"}
    save(tree, "inline-guard", body)
    result = run(tree)
    assert result.returncode == 1
    lines = offending_lines(result, "ghost-pair-2")
    assert lines
    assert any("inline-guard" in l and "Guard outcomes" in l for l in lines), lines


def test_l1_tooltip_without_passed_and_total_fails_gate__scenario_l1_tooltip_lists_fields(tree):
    body = load(tree, "l1-pass-rate")
    body["panels"][0]["options"] = {"tooltip": {"mode": "multi"}}
    save(tree, "l1-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    assert "l1-pass-rate" in output(result)


@pytest.mark.parametrize("missing", ["passed", "total"])
def test_l1_tooltip_missing_one_field_fails_gate__scenario_l1_tooltip_lists_fields(tree, missing):
    body = load(tree, "l1-pass-rate")
    fields = [f for f in ("passed", "total") if f != missing]
    body["panels"][0]["options"] = {"tooltip": {"mode": "multi", "fields": fields}}
    save(tree, "l1-pass-rate", body)
    result = run(tree)
    assert result.returncode == 1
    assert "l1-pass-rate" in output(result)


def test_l1_tooltip_listing_passed_and_total_passes_gate__scenario_l1_tooltip_lists_fields(tree):
    result = run(tree)
    assert result.returncode == 0, output(result)
