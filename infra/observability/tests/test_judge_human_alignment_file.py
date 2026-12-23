import json
import re
import subprocess
import sys

from test_check_dashboards import SCRIPT
from test_llm_eval_dashboards_files import DASH_DIR, DS_FILE, panels, refs, sqls

PATH = DASH_DIR / "judge-human-alignment.json"
VIEW = "eval_dash.judge_human_agreement"


def load():
    return json.loads(PATH.read_text())


def timeseries():
    return [p for p in panels(load()) if p.get("type") == "timeseries"]


def tables():
    return [p for p in panels(load()) if p.get("type") == "table"]


def panel_sql(panel):
    return " ".join(t["rawSql"] for t in panel.get("targets", []) if "rawSql" in t)


def test_file_is_provisioned_with_matching_uid__scenario_fresh_stack_loads_every_dashboard():
    body = load()
    assert body["uid"] == "judge-human-alignment"
    assert body["title"]
    assert body.get("editable") is False
    assert body.get("id") is None


def test_range_refresh_and_datasource__scenario_default_ranges_are_set():
    body = load()
    assert body["time"]["from"] == "now-30d"
    assert body["refresh"] == "1m"
    assert {r["uid"] for r in refs(body)} == {"eval-db"}


def test_every_query_reads_the_agreement_view_with_time_filter__scenario_precision_and_recall_per_judge():
    queries = sqls(load())
    assert queries
    for sql in queries:
        assert VIEW in sql
        assert "$__timeFilter(ts)" in sql


def test_precision_and_recall_panels_per_judge__scenario_precision_and_recall_per_judge():
    found = {}
    for panel in timeseries():
        sql = panel_sql(panel).lower()
        assert re.search(r"\bjudge\s+as\s+metric\b", sql)
        for column in ("fail_precision", "fail_recall"):
            if re.search(rf"\b{column}\b", sql):
                found[column] = sql
    assert set(found) == {"fail_precision", "fail_recall"}
    assert found["fail_precision"] != found["fail_recall"]


def test_columns_are_shown_unchanged__scenario_precision_and_recall_per_judge():
    for sql in sqls(load()):
        low = sql.lower()
        for fn in ("avg(", "sum(", "min(", "max(", "*", "/"):
            assert fn not in low, (fn, sql)
        assert "group by" not in low


def test_raw_agreement_is_not_shown__scenario_precision_and_recall_per_judge():
    for sql in sqls(load()):
        select = sql.lower().split(" from ")[0]
        assert "agreement" not in select


def test_table_shows_compared_trace_count__scenario_compared_trace_count_is_shown():
    assert tables()
    sql = " ".join(panel_sql(p) for p in tables()).lower()
    assert re.search(r"\bn_traces\b", sql)
    assert re.search(r"\bjudge\b", sql)


def test_no_series_is_filled_with_zero__scenario_judge_without_human_labels_is_not_drawn_as_zero():
    body = load()
    for sql in sqls(body):
        low = sql.lower()
        assert "coalesce(" not in low
        assert "generate_series" not in low
        assert "left join" not in low
    for panel in panels(body):
        assert panel.get("fieldConfig", {}).get("defaults", {}).get("noValue") in (None, "No data")
        if panel.get("type") == "timeseries":
            assert panel["fieldConfig"]["defaults"].get("custom", {}).get("insertNulls") in (None, False)


def test_low_sample_mark_uses_constant_twenty__scenario_judge_with_too_few_traces_is_marked():
    sql = " ".join(panel_sql(p) for p in tables())
    assert re.search(r"(?i)case\s+when\s+n_traces\s*<\s*20\s+then\s+'low sample'", sql)


def test_real_folder_passes_gate__scenario_precision_and_recall_per_judge():
    result = subprocess.run(
        [sys.executable, str(SCRIPT), "--dashboards", str(DASH_DIR), "--datasources", str(DS_FILE)],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 0, result.stdout + result.stderr
