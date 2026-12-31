import pytest
import yaml
from test_outbox_alert import RULES, promtool

COUNTER = "marketplace_logistics_parcel_events_refused_total"
ALERT = {
    "exp_labels": {"severity": "warning", "service": "logistics", "exported_job": "logistics"},
    "exp_annotations": {
        "summary": "logistics refused a shipped order; it has no parcel",
        "runbook": "docs/runbooks/alerts.md",
    },
}


def series(instance="collector-1"):
    return f'{COUNTER}{{exported_job="logistics",instance="{instance}"}}'


@pytest.mark.parametrize(
    ("values", "expected"),
    [
        ("0x30", {"20m": []}),
        ("0x5 1x25", {"5m": [], "7m": [ALERT], "30m": [ALERT]}),
        ("_x5 1x25", {"5m": [], "7m": [ALERT]}),
        ("0x5 1x1500", {"7m": [ALERT], "1500m": []}),
    ],
    ids=["no-refusal", "a-refusal", "a-refusal-before-the-first-export", "a-day-later"],
)
def test_a_refused_shipped_order_fires(tmp_path, values, expected):
    case = {
        "rule_files": [str(RULES)],
        "evaluation_interval": "1m",
        "tests": [
            {
                "interval": "1m",
                "input_series": [{"series": series(), "values": values}],
                "alert_rule_test": [
                    {"eval_time": at, "alertname": "ParcelNotCreated", "exp_alerts": alerts}
                    for at, alerts in expected.items()
                ],
            }
        ],
    }
    (tmp_path / "case.yml").write_text(yaml.safe_dump(case))
    promtool("test", "rules", "case.yml", cwd=tmp_path)
