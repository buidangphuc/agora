import pytest
import yaml
from test_outbox_alert import ROOT, RULES
from test_undo_alerts import RUNBOOK, check

HOLDS = 'marketplace_order_dispute_holds{{exported_job="order",state="{state}",instance="{instance}"}}'
ALERTS = {
    "DisputeTooOld": ("old", "order holds money for 1 dispute(s) that are older than 5 days"),
    "DisputeHoldUnconfirmed": (
        "unconfirmed",
        "order has held money for 1 return(s) for 24 hours without news of a dispute",
    ),
}


def every_series(on):
    return {
        HOLDS.format(state=state, instance=instance): "1x10 0x10" if name == on else "0x20"
        for name, (state, _) in ALERTS.items()
        for instance in ("a", "b")
    }


def check_at(tmp_path, series, at, fired):
    expected = {name: [] for name in ALERTS}
    if fired:
        expected[fired] = [
            {
                "exp_labels": {"severity": "warning", "service": "order", "exported_job": "order"},
                "exp_annotations": {"summary": ALERTS[fired][1], "runbook": RUNBOOK},
            }
        ]
    check(tmp_path, series, expected, at)


@pytest.mark.parametrize("fired", list(ALERTS))
def test_each_alert_fires_alone(tmp_path, fired):
    check_at(tmp_path, every_series(fired), "4m", None)
    check_at(tmp_path, every_series(fired), "6m", fired)
    check_at(tmp_path, every_series(fired), "10m", fired)
    check_at(tmp_path, every_series(fired), "20m", None)


def test_without_a_waiting_dispute_nothing_fires(tmp_path):
    check_at(tmp_path, every_series(None), "10m", None)


def test_the_runbook_names_each_alert():
    groups = yaml.safe_load(RULES.read_text())["groups"]
    names = [r["alert"] for g in groups if g["name"] == "marketplace-dispute" for r in g["rules"]]
    assert sorted(names) == sorted(ALERTS)
    lines = (ROOT / RUNBOOK).read_text().splitlines()
    for name in names:
        assert any(line.startswith(f"| `{name}` |") for line in lines), name
        assert f"## {name}" in lines, name
