from test_reconciliation_alert import check

RUNBOOK = "docs/runbooks/alerts.md"
OWED = 'marketplace_order_xu_owed{exported_job="order",kind="%s",instance="%s"}'


def test_xu_that_wait_too_long_fire(tmp_path):
    alert = {
        "exp_labels": {
            "severity": "warning",
            "service": "order",
            "exported_job": "order",
            "kind": "return",
        },
        "exp_annotations": {
            "summary": "order owes the xu of 2 return(s) for more than an hour",
            "runbook": RUNBOOK,
        },
    }
    series = {OWED % ("return", "a"): "2x20", OWED % ("return", "b"): "2x20"}
    check(tmp_path, series, "XuReturnOwed", {"4m": [], "5m": [alert]})


def test_without_old_rows_nothing_fires(tmp_path):
    series = {OWED % (kind, "a"): "0x60" for kind in ("cancel", "return", "goodwill")}
    check(tmp_path, series, "XuReturnOwed", {"1h": []})
