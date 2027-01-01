from test_reconciliation_alert import check

RUNBOOK = "docs/runbooks/alerts.md"
OWED = 'marketplace_order_stock_owed{exported_job="order",instance="%s"}'


def test_stock_that_waits_too_long_fires(tmp_path):
    alert = {
        "exp_labels": {"severity": "warning", "service": "order", "exported_job": "order"},
        "exp_annotations": {
            "summary": "order has not put the units of 2 return(s) back into the stock for more than an hour",
            "runbook": RUNBOOK,
        },
    }
    series = {OWED % "a": "2x20", OWED % "b": "2x20"}
    check(tmp_path, series, "StockReturnOwed", {"4m": [], "5m": [alert]})


def test_without_old_marks_nothing_fires(tmp_path):
    check(tmp_path, {OWED % "a": "0x60"}, "StockReturnOwed", {"1h": []})
