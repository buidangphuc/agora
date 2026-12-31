import pytest
import yaml
from test_outbox_alert import RULES, promtool

REFUSED = "marketplace_order_parcel_events_refused_total"
AGE = "marketplace_order_parcel_event_age_seconds"
LABELS = {"severity": "warning", "service": "order", "exported_job": "order"}


def alert(summary):
    return {
        "exp_labels": LABELS,
        "exp_annotations": {"summary": summary, "runbook": "docs/runbooks/alerts.md"},
    }


def run(tmp_path, metric, name, values, expected):
    case = {
        "rule_files": [str(RULES)],
        "evaluation_interval": "1m",
        "tests": [
            {
                "interval": "1m",
                "input_series": [
                    {"series": f'{metric}{{exported_job="order",instance="collector-1"}}', "values": values}
                ],
                "alert_rule_test": [
                    {"eval_time": at, "alertname": name, "exp_alerts": alerts}
                    for at, alerts in expected.items()
                ],
            }
        ],
    }
    (tmp_path / "case.yml").write_text(yaml.safe_dump(case))
    promtool("test", "rules", "case.yml", cwd=tmp_path)


REFUSAL = alert("order refused the news of a parcel; its order does not follow")


@pytest.mark.parametrize(
    ("values", "expected"),
    [
        ("0x30", {"20m": []}),
        ("0x5 1x25", {"5m": [], "7m": [REFUSAL], "30m": [REFUSAL]}),
        ("_x5 1x25", {"5m": [], "7m": [REFUSAL]}),
        ("0x5 1x1500", {"7m": [REFUSAL], "1500m": []}),
    ],
    ids=["no-refusal", "a-refusal", "a-refusal-before-the-first-export", "a-day-later"],
)
def test_a_refused_parcel_event_fires(tmp_path, values, expected):
    run(tmp_path, REFUSED, "ParcelEventRefused", values, expected)


def test_a_waiting_parcel_event_fires_and_ends_at_zero(tmp_path):
    waiting = alert("order has not applied a parcel event for 1200 seconds; all later ones wait")
    run(tmp_path, AGE, "ParcelEventWaiting", "1200x10 0x10", {"4m": [], "6m": [waiting], "12m": []})


def test_a_young_or_no_waiting_parcel_event_stays_quiet(tmp_path):
    run(tmp_path, AGE, "ParcelEventWaiting", "0x10 900x10", {"8m": [], "19m": []})
