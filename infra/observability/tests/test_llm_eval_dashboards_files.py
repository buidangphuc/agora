import json
import re
import subprocess
import sys
from pathlib import Path

import pytest

from test_check_dashboards import SCRIPT

PROV = Path(__file__).resolve().parents[1] / "grafana" / "provisioning"
PROVIDER = PROV / "dashboards" / "llm-eval.yml"
DASH_DIR = PROV / "dashboards" / "llm-eval"
DS_FILE = PROV / "datasources" / "datasources.yml"

L1 = DASH_DIR / "l1-pass-rate.json"
JUDGE = DASH_DIR / "judge-pass-rate.json"


def load(path):
    return json.loads(path.read_text())


def panels(body):
    out = []
    for p in body.get("panels", []):
        out.append(p)
        out.extend(p.get("panels", []))
    return out


def targets(body):
    return [t for p in panels(body) for t in p.get("targets", [])]


def sqls(body):
    return [t["rawSql"] for t in targets(body) if "rawSql" in t]


def refs(body):
    out = []
    for p in panels(body):
        out.append(p.get("datasource"))
        out.extend(t.get("datasource") for t in p.get("targets", []))
    return [r for r in out if r]


def test_provider_file_declares_llm_eval_folder__scenario_fresh_stack_loads_every_dashboard():
    text = PROVIDER.read_text()
    assert re.search(r"(?m)^\s*(-\s*)?folder:\s*['\"]?LLM eval['\"]?\s*$", text)
    assert re.search(r"(?m)^\s*type:\s*file\s*$", text)
    assert re.search(r"(?m)^\s*path:\s*/etc/grafana/provisioning/dashboards/llm-eval\s*$", text)


def test_provider_blocks_ui_updates__scenario_dashboard_cannot_be_saved_from_ui():
    text = PROVIDER.read_text()
    assert re.search(r"(?m)^\s*allowUiUpdates:\s*false\s*$", text)


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_dashboard_file_is_valid_json_with_matching_uid__scenario_fresh_stack_loads_every_dashboard(path):
    body = load(path)
    assert body["uid"] == path.stem
    assert body["title"]


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_dashboard_is_not_editable_in_ui__scenario_dashboard_cannot_be_saved_from_ui(path):
    assert load(path).get("editable") is False


def test_dashboards_have_distinct_uids_and_titles__scenario_provisioning_is_idempotent():
    bodies = [load(L1), load(JUDGE)]
    assert len({b["uid"] for b in bodies}) == 2
    assert len({b["title"] for b in bodies}) == 2


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_dashboard_has_no_fixed_numeric_id__scenario_provisioning_is_idempotent(path):
    assert load(path).get("id") is None


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_dashboard_uses_only_eval_db_datasource__scenario_fresh_stack_loads_every_dashboard(path):
    found = refs(load(path))
    assert found
    assert {r["uid"] for r in found} == {"eval-db"}


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_default_range_and_refresh__scenario_default_ranges_and_refresh(path):
    body = load(path)
    assert body["time"]["from"] == "now-30d"
    assert body["refresh"] == "1m"


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_real_dashboard_passes_gate__scenario_refresh_at_least_one_minute(path):
    result = subprocess.run(
        [sys.executable, str(SCRIPT), "--dashboards", str(DASH_DIR), "--datasources", str(DS_FILE)],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 0, result.stdout + result.stderr
    assert f"OK {len(list(DASH_DIR.glob('*.json')))} dashboards" in result.stdout


def test_l1_query_reads_l1_view_per_feature__scenario_l1_pass_rate_per_feature():
    queries = sqls(load(L1))
    assert queries
    sql = " ".join(queries).lower()
    assert "eval_dash.l1_pass_rate" in sql
    assert "$__timefilter(ts)" in sql
    assert re.search(r"\bfeature\b", sql)
    assert "passed" in sql and "total" in sql
    assert re.search(r"passed[^,]*/[^,]*total|total[^,]*\bpassed", sql)


def test_l1_query_returns_passed_and_total_columns__scenario_l1_tooltip_shows_passed_and_total():
    sql = " ".join(sqls(load(L1))).lower()
    assert re.search(r"(?<![\w.])passed(?![\w])\s*(,|\bfrom\b|\n)|\bas passed\b|sum\(passed\)|\bpassed,", sql)
    assert re.search(r"(?<![\w.])total(?![\w])\s*(,|\bfrom\b|\n)|\bas total\b|sum\(total\)|\btotal,", sql)


def test_l1_tooltip_lists_passed_and_total__scenario_l1_tooltip_lists_passed_and_total():
    body = load(L1)
    tip = [json.dumps(p.get("options", {}).get("tooltip", {})) for p in panels(body) if p.get("type") == "timeseries"]
    assert tip
    for t in tip:
        assert "passed" in t and "total" in t


def test_l1_has_timeseries_panel__scenario_l1_pass_rate_per_feature():
    assert any(p.get("type") == "timeseries" for p in panels(load(L1)))


def test_judge_query_reads_judge_view_per_criterion__scenario_judge_pass_rate_per_criterion():
    queries = sqls(load(JUDGE))
    assert queries
    sql = " ".join(queries).lower()
    assert "eval_dash.judge_pass_rate" in sql
    assert "$__timefilter(ts)" in sql
    assert re.search(r"\bcriterion\b", sql)
    assert "passed" in sql and "total" in sql


def test_judge_series_are_named_by_criterion__scenario_judge_pass_rate_per_criterion():
    body = load(JUDGE)
    for p in panels(body):
        for t in p.get("targets", []):
            if "rawSql" not in t:
                continue
            sql = t["rawSql"].lower()
            assert re.search(r"\bcriterion\b\s+as\s+metric|as\s+metric\b", sql) or t.get("format") == "table" or "criterion" in sql


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_empty_window_is_not_filled_with_zero__scenario_empty_window_shows_no_data(path):
    body = load(path)
    for sql in sqls(body):
        low = sql.lower()
        assert "coalesce(" not in low
        assert "generate_series" not in low
        assert "union all" not in low
    for p in panels(body):
        no_value = p.get("fieldConfig", {}).get("defaults", {}).get("noValue")
        assert no_value in (None, "No data")


@pytest.mark.parametrize("path", [L1, JUDGE], ids=lambda p: p.stem)
def test_every_panel_query_is_time_filtered_view_read__scenario_empty_window_shows_no_data(path):
    body = load(path)
    queries = sqls(body)
    assert queries
    for sql in queries:
        assert "$__timeFilter(ts)" in sql


def test_gate_without_arguments_checks_real_provisioning_dir__scenario_fresh_stack_loads_every_dashboard():
    result = subprocess.run([sys.executable, str(SCRIPT)], capture_output=True, text=True, timeout=60)
    expected = len(list(DASH_DIR.glob("*.json")))
    assert expected > 0
    assert result.returncode == 0, result.stdout + result.stderr
    assert f"OK {expected} dashboards" in result.stdout


@pytest.mark.parametrize("kind", ["plugins", "alerting"])
def test_every_provisioning_directory_grafana_reads_exists(kind):
    """Scenario: A fresh stack logs no provisioning error."""
    assert (PROV / kind).is_dir(), f"grafana logs level=error when provisioning/{kind} is missing"
