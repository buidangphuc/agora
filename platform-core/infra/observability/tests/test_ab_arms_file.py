import json
import re

from test_llm_eval_dashboards_files import DASH_DIR, panels, refs, sqls

PATH = DASH_DIR / "ab-arms.json"
VIEW = "eval_dash.ab_arm_metrics"
COLUMNS = {
    "Card click rate": "card_click_rate",
    "Add-to-cart rate": "add_to_cart_rate",
    "Error rate": "error_rate",
    "P95 latency": "p95_latency_ms",
    "Token cost": "token_cost",
}
BUSINESS = ("Card click rate", "Add-to-cart rate")
GUARDRAILS = ("Error rate", "P95 latency", "Token cost")
RATES = ("Card click rate", "Add-to-cart rate", "Error rate")


def load():
    return json.loads(PATH.read_text())


def by_title():
    return {p["title"]: p for p in panels(load())}


def panel_sql(panel):
    return " ".join(t["rawSql"] for t in panel.get("targets", []) if "rawSql" in t)


def test_file_is_provisioned_with_matching_uid__scenario_two_arms_side_by_side():
    body = load()
    assert body["uid"] == "ab-arms"
    assert body["title"]
    assert body.get("editable") is False
    assert body.get("id") is None
    assert body["time"]["from"] == "now-30d"
    assert body["refresh"] == "1m"


def test_panels_are_the_five_named_ones__scenario_two_arms_side_by_side():
    assert set(by_title()) == set(COLUMNS)


def test_every_panel_reads_its_column_from_the_view__scenario_guardrails_per_arm_come_from_the_same_view():
    assert {r["uid"] for r in refs(load())} == {"eval-db"}
    for title, column in COLUMNS.items():
        sql = panel_sql(by_title()[title])
        assert VIEW in sql
        assert re.search(r"\$__timeFilter\((\w+\.)?day\)", sql)
        assert re.search(rf"\b{column}\b", sql)
        assert re.search(r"\barm\s+as\s+metric\b", sql, re.IGNORECASE)


def test_arm_names_come_from_data__scenario_arm_missing_from_data_is_not_invented():
    text = PATH.read_text()
    assert "candidate" not in text
    for title, panel in by_title().items():
        sql = panel_sql(panel).lower()
        assert "coalesce(" not in sql
        assert "generate_series" not in sql
        assert "union" not in sql
        if title != "P95 latency":
            assert "'control'" not in sql


def test_arm_colours_are_shared_by_name__scenario_arm_colours_are_shared():
    for panel in by_title().values():
        assert panel["fieldConfig"]["defaults"]["color"]["mode"] == "palette-classic-by-name"


def test_business_left_guardrails_right__scenario_guardrail_breach_visible_next_to_business_gain():
    panels_ = by_title()
    for title in BUSINESS:
        assert panels_[title]["gridPos"]["x"] == 0
    for title in GUARDRAILS:
        assert panels_[title]["gridPos"]["x"] >= 12


def test_breach_column_computed_in_sql__scenario_breach_column_is_computed_in_sql():
    sql = re.sub(r"\s+", " ", panel_sql(by_title()["P95 latency"]).lower())
    assert re.search(r"case when \w+\.arm <> 'control' and \w+\.p95_latency_ms > 1\.2 \* \w+\.p95_latency_ms then 1 else 0 end as breach", sql)
    assert re.search(r"join eval_dash\.ab_arm_metrics \w+ on \w+\.day = \w+\.day and \w+\.arm = 'control'", sql)


def test_small_gap_is_not_breach__scenario_small_latency_gap_is_not_a_breach():
    sql = panel_sql(by_title()["P95 latency"])
    assert "1.2 *" in sql
    assert ">=" not in sql


def test_only_latency_has_breach_rule__scenario_breach_column_is_computed_in_sql():
    for title, panel in by_title().items():
        if title != "P95 latency":
            assert "breach" not in json.dumps(panel)


def breach_target(panel):
    found = [t for t in panel["targets"] if " as breach" in re.sub(r"\s+", " ", t.get("rawSql", "").lower())]
    assert len(found) == 1
    return found[0]


def test_breach_override_colours_red__scenario_guardrail_breach_is_visible_next_to_business_gain():
    panel = by_title()["P95 latency"]
    ref = breach_target(panel)["refId"]
    overrides = [o for o in panel["fieldConfig"]["overrides"] if o["matcher"] == {"id": "byFrameRefID", "options": ref}]
    assert overrides
    props = {p["id"]: p["value"] for p in overrides[0]["properties"]}
    assert props["color"]["mode"] == "thresholds"
    steps = props["thresholds"]["steps"]
    assert steps[-1] == {"color": "red", "value": 1}
    assert props["custom.hideFrom"]["legend"] is True


def test_business_gain_stays_visible__scenario_business_gain_stays_visible_beside_a_breach():
    panel = by_title()["Card click rate"]
    assert not any("hideFrom" in json.dumps(o) for o in panel["fieldConfig"]["overrides"])


def test_rate_panels_skip_arms_with_zero_replies__scenario_an_arm_with_0_replies():
    for title in RATES:
        panel = by_title()[title]
        sql = panel_sql(panel).lower()
        assert re.search(r"\breplies\s*>\s*0\b", sql)
        assert panel["fieldConfig"]["defaults"].get("noValue") == "No data"


def test_p95_series_is_named_by_the_arm_alone__scenario_arm_colours_are_shared():
    panel = by_title()["P95 latency"]
    breach = breach_target(panel)
    (latency,) = [t for t in panel["targets"] if t is not breach]
    sql = re.sub(r"\s+", " ", latency["rawSql"].lower())
    assert "p95_latency_ms" in sql
    assert "breach" not in sql
    assert not any(
        p["id"] == "displayName" for o in panel["fieldConfig"]["overrides"] for p in o["properties"]
    ), "a displayName override hashes the same template for every arm, so both arms get one colour"
