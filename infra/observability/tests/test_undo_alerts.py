import pytest
import yaml
from test_outbox_alert import RULES, promtool

RUNBOOK = "docs/runbooks/alerts.md"
OPEN = 'marketplace_order_undos_open{{exported_job="order",state="{state}",instance="{instance}"}}'
LOOSE = (
    'marketplace_payment_unmatched_refunds_failed{{exported_job="payment",instance="{instance}"}}'
)
SERIES = {
    "UndoNotBooked": (OPEN, "waiting"),
    "UndoRefused": (OPEN, "refused"),
    "RefundStuck": (OPEN, "stuck"),
    "RefundOnTheWayTooLong": (OPEN, "on_the_way"),
    "LooseRefundFailed": (LOOSE, ""),
}
ALERTS = {
    "UndoNotBooked": (
        "warning",
        "order",
        "order has 1 undo(s) that payment has not booked, or whose cash it does not know,"
        " for more than 15 minutes",
    ),
    "UndoRefused": ("critical", "order", "payment refused 1 undo(s)"),
    "RefundStuck": ("warning", "order", "1 refund(s) could not be sent to the buyer"),
    "RefundOnTheWayTooLong": (
        "warning",
        "order",
        "1 refund(s) are on their way for more than 3 days",
    ),
    "LooseRefundFailed": (
        "warning",
        "payment",
        "payment could not send back 1 sum(s) of money that fit no order",
    ),
}


def every_series(on):
    return {
        template.format(state=state, instance=instance): "1x20" if name == on else "0x20"
        for name, (template, state) in SERIES.items()
        for instance in ("a", "b")
    }


def check(tmp_path, series, expected, at="10m"):
    case = {
        "rule_files": [str(RULES)],
        "evaluation_interval": "1m",
        "tests": [
            {
                "interval": "1m",
                "input_series": [{"series": s, "values": v} for s, v in series.items()],
                "alert_rule_test": [
                    {"eval_time": at, "alertname": name, "exp_alerts": alerts}
                    for name, alerts in expected.items()
                ],
            }
        ],
    }
    (tmp_path / "case.yml").write_text(yaml.safe_dump(case))
    promtool("test", "rules", "case.yml", cwd=tmp_path)


@pytest.mark.parametrize("fired", list(SERIES))
def test_each_alert_fires_alone(tmp_path, fired):
    severity, job, summary = ALERTS[fired]
    alert = {
        "exp_labels": {"severity": severity, "service": job, "exported_job": job},
        "exp_annotations": {"summary": summary, "runbook": RUNBOOK},
    }
    check(tmp_path, every_series(fired), {name: [alert] if name == fired else [] for name in SERIES})


def test_without_open_undos_nothing_fires(tmp_path):
    check(tmp_path, every_series(None), {name: [] for name in SERIES})
