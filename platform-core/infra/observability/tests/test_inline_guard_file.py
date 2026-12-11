import json
import re

from test_llm_eval_dashboards_files import DASH_DIR, panels, refs

PATH = DASH_DIR / "inline-guard.json"
OUTCOMES = ("fail", "regenerated_pass", "safe_answer", "guard_error")


def load():
    return json.loads(PATH.read_text())


def exprs(panel):
    return [t["expr"] for t in panel.get("targets", []) if "expr" in t]


def outcome_panel(outcome):
    found = [p for p in panels(load()) if any(f'outcome="{outcome}"' in e for e in exprs(p))]
    assert len(found) == 1, outcome
    return found[0]


def budget_panels():
    return [p for p in panels(load()) if any("eval_guard_duration_seconds_bucket" in e for e in exprs(p))]


def regen_panels():
    return [p for p in panels(load()) if any("eval_guard_regenerate_duration_seconds_bucket" in e for e in exprs(p))]


def test_file_is_provisioned_with_matching_uid__scenario_outcome_rates():
    body = load()
    assert body["uid"] == "inline-guard"
    assert body["title"]
    assert body.get("editable") is False
    assert body.get("id") is None
    assert body["refresh"] == "1m"


def test_default_range_is_six_hours__scenario_default_ranges_are_set():
    assert load()["time"]["from"] == "now-6h"


def test_reads_prometheus_only__scenario_outcome_rates():
    assert {r["uid"] for r in refs(load())} == {"prometheus"}


def test_one_rate_panel_per_outcome_by_feature__scenario_outcome_rates():
    for outcome in OUTCOMES:
        panel = outcome_panel(outcome)
        (expr,) = exprs(panel)
        assert re.search(r"sum by \(feature\)\s*\(\s*rate\(eval_guard_decisions_total\{outcome=\"" + outcome, expr)
        assert re.search(r"/\s*\(\s*sum by \(feature\)\s*\(\s*rate\(eval_guard_decisions_total\[5m\]\)\s*\)\s*>\s*0\s*\)", expr)
        assert panel["targets"][0]["legendFormat"] == "{{feature}}"
        assert panel["fieldConfig"]["defaults"]["unit"] == "percentunit"


def test_outcome_rates_include_every_mode__scenario_flag_feature_appears_in_outcome_panels():
    for outcome in OUTCOMES:
        (expr,) = exprs(outcome_panel(outcome))
        assert "mode=" not in expr


def test_no_series_is_invented_for_missing_outcome__scenario_flag_feature_has_no_safe_answer_series():
    (expr,) = exprs(outcome_panel("safe_answer"))
    assert "or vector" not in expr
    assert "absent(" not in expr


def test_empty_window_is_no_data__scenario_no_guarded_replies_in_the_window():
    for outcome in OUTCOMES:
        panel = outcome_panel(outcome)
        assert panel["fieldConfig"]["defaults"].get("noValue") == "No data"
        (expr,) = exprs(panel)
        assert "or vector" not in expr


def test_budget_panel_p95_hold_only_with_red_threshold__scenario_guard_p95_over_budget_turns_red():
    (panel,) = budget_panels()
    (expr,) = exprs(panel)
    assert re.search(r"histogram_quantile\(0\.95,\s*sum by \(feature, le\)", expr)
    assert 'mode="hold"' in expr
    defaults = panel["fieldConfig"]["defaults"]
    assert defaults["unit"] == "s"
    steps = defaults["thresholds"]["steps"]
    assert steps[-1] == {"color": "red", "value": 0.8}
    assert defaults["custom"]["thresholdsStyle"]["mode"] in ("line", "line+area", "dashed")
    assert defaults["color"]["mode"] == "thresholds"


def test_flag_feature_is_not_in_budget_panel__scenario_flag_feature_is_not_compared_with_the_budget():
    (panel,) = budget_panels()
    (expr,) = exprs(panel)
    assert 'mode="flag"' not in expr
    assert 'mode="hold"' in expr


def test_regeneration_p95_is_separate_without_budget__scenario_guard_p95_over_budget_turns_red():
    (panel,) = regen_panels()
    assert panel not in budget_panels()
    defaults = panel["fieldConfig"]["defaults"]
    assert defaults.get("custom", {}).get("thresholdsStyle", {}).get("mode", "off") == "off"
    assert "0.8" not in json.dumps(panel.get("fieldConfig"))
