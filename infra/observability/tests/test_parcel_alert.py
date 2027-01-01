import re

import pytest
import yaml
from test_outbox_alert import CLUSTER_RULES, ROOT, RULES, promtool

CLUSTER_PROMETHEUS = ROOT / "infra/gitops/platform/monitoring/prometheus.yaml"
SECONDS = {"s": 1, "m": 60, "h": 3600, "d": 86400}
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


def test_the_cluster_prometheus_keeps_what_the_rules_look_back_on():
    looked_back = [
        int(number) * SECONDS[unit]
        for number, unit in re.findall(r"(?:\[|offset )(\d+)([smhd])", CLUSTER_RULES.read_text())
    ]
    number, unit = re.search(
        r"--storage\.tsdb\.retention\.time=(\d+)([smhd])", CLUSTER_PROMETHEUS.read_text()
    ).groups()
    assert int(number) * SECONDS[unit] > max(looked_back)


WAITING = {
    "exp_labels": ALERT["exp_labels"],
    "exp_annotations": {
        "summary": "logistics has not made the parcel of a shipped order for 1200 seconds; all later ones wait",
        "runbook": "docs/runbooks/alerts.md",
    },
}


@pytest.mark.parametrize(
    ("values", "expected"),
    [
        ("1200x10 0x10", {"4m": [], "6m": [WAITING], "12m": []}),
        ("0x10 900x10", {"8m": [], "19m": []}),
    ],
    ids=["waiting-then-stored", "young-or-none"],
)
def test_a_waiting_hand_over_fires(tmp_path, values, expected):
    case = {
        "rule_files": [str(RULES)],
        "evaluation_interval": "1m",
        "tests": [
            {
                "interval": "1m",
                "input_series": [
                    {
                        "series": 'marketplace_logistics_parcel_event_age_seconds{exported_job="logistics",instance="collector-1"}',
                        "values": values,
                    }
                ],
                "alert_rule_test": [
                    {"eval_time": at, "alertname": "ParcelHandOverWaiting", "exp_alerts": alerts}
                    for at, alerts in expected.items()
                ],
            }
        ],
    }
    (tmp_path / "case.yml").write_text(yaml.safe_dump(case))
    promtool("test", "rules", "case.yml", cwd=tmp_path)
