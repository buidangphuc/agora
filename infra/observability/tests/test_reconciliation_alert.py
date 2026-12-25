import yaml
from test_outbox_alert import RULES, promtool

RUNBOOK = "docs/runbooks/reconciliation.md"
OPEN = 'marketplace_reconciliation_open_items{exported_job="payment",rule="payment_order",instance="%s"}'
LAST = 'marketplace_reconciliation_last_success_seconds{exported_job="payment"}'


def check(tmp_path, series, alertname, expected):
    case = {
        "rule_files": [str(RULES)],
        "evaluation_interval": "1m",
        "tests": [
            {
                "interval": "1m",
                "input_series": [{"series": s, "values": v} for s, v in series.items()],
                "alert_rule_test": [
                    {"eval_time": at, "alertname": alertname, "exp_alerts": alerts}
                    for at, alerts in expected.items()
                ],
            }
        ],
    }
    (tmp_path / "case.yml").write_text(yaml.safe_dump(case))
    promtool("test", "rules", "case.yml", cwd=tmp_path)


def test_an_open_item_fires(tmp_path):
    alert = {
        "exp_labels": {
            "severity": "warning",
            "service": "payment",
            "exported_job": "payment",
            "rule": "payment_order",
        },
        "exp_annotations": {
            "summary": "payment has 2 open difference(s) under payment_order",
            "runbook": RUNBOOK,
        },
    }
    series = {OPEN % "a": "2x20", OPEN % "b": "2x20"}
    check(tmp_path, series, "ReconciliationOpenItems", {"4m": [], "5m": [alert]})


def test_a_job_that_stopped_fires(tmp_path):
    alert = {
        "exp_labels": {"severity": "warning", "service": "payment", "exported_job": "payment"},
        "exp_annotations": {
            "summary": "payment has had no successful reconciliation for 26 hours",
            "runbook": RUNBOOK,
        },
    }
    series = {LAST: "0x1700"}
    check(tmp_path, series, "ReconciliationNotRunning", {"26h": [], "26h20m": [alert]})


def test_a_clean_job_fires_nothing(tmp_path):
    series = {OPEN % "a": "0x1700", LAST: "0+60x1700"}
    for name in ("ReconciliationOpenItems", "ReconciliationNotRunning"):
        check(tmp_path, series, name, {"28h": []})
