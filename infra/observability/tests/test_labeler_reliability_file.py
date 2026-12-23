import json
import re

from test_llm_eval_dashboards_files import DASH_DIR, panels, refs, sqls

PATH = DASH_DIR / "labeler-reliability.json"
VIEW = "eval_dash.labeler_reliability"
FORBIDDEN = ("labeler_id", "user_id", "email", "trace_id", "username", "critique", "label_text", "account")


def load():
    return json.loads(PATH.read_text())


def tables():
    return [p for p in panels(load()) if p.get("type") == "table"]


def test_file_is_provisioned_with_matching_uid__scenario_reliability_table():
    body = load()
    assert body["uid"] == "labeler-reliability"
    assert body["title"]
    assert body.get("editable") is False
    assert body.get("id") is None
    assert body["time"]["from"] == "now-30d"
    assert body["refresh"] == "1m"
    assert {r["uid"] for r in refs(body)} == {"eval-db"}


def test_table_reads_view_with_time_filter__scenario_reliability_table():
    assert tables()
    queries = sqls(load())
    assert queries
    for sql in queries:
        assert VIEW in sql
        assert "$__timeFilter(ts)" in sql


def test_table_shows_pseudonym_and_the_four_values__scenario_reliability_table():
    sql = " ".join(sqls(load())).lower()
    for column in ("labeler_pseudonym", "gold_accuracy", "self_consistency", "kappa", "weight", "n_labels"):
        assert re.search(rf"\b{column}\b", sql), column


def test_one_row_per_pseudonym__scenario_reliability_table():
    sql = " ".join(sqls(load())).lower()
    assert re.search(r"distinct\s+on\s*\(\s*labeler_pseudonym\s*\)", sql)
    assert re.search(r"order\s+by\s+labeler_pseudonym\s*,\s*ts\s+desc", sql)


def test_no_identity_column_anywhere__scenario_identity_columns_are_absent_from_every_query():
    text = PATH.read_text().lower()
    for column in FORBIDDEN:
        assert not re.search(rf"(?<![\w]){column}(?![\w])", text), column


def test_weight_zero_row_is_red__scenario_labeller_below_threshold_is_highlighted():
    found = False
    for panel in tables():
        for override in panel.get("fieldConfig", {}).get("overrides", []):
            if override.get("matcher", {}).get("options") != "weight":
                continue
            props = {p["id"]: p["value"] for p in override.get("properties", [])}
            cell = props.get("custom.cellOptions", {})
            assert cell.get("type") == "color-background"
            assert cell.get("applyToRow") is True
            mappings = props.get("mappings", [])
            colours = [
                m["options"]["0"]["color"]
                for m in mappings
                if m.get("type") == "value" and "0" in m.get("options", {})
            ]
            assert colours == ["red"]
            found = True
    assert found


def test_weight_zero_row_is_solid_red__scenario_labeller_below_threshold_is_highlighted():
    found = False
    for panel in tables():
        for override in panel.get("fieldConfig", {}).get("overrides", []):
            if override.get("matcher", {}).get("options") != "weight":
                continue
            props = {p["id"]: p["value"] for p in override.get("properties", [])}
            assert props.get("custom.cellOptions", {}).get("mode") == "basic"
            found = True
    assert found
