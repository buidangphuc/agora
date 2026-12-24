from __future__ import annotations

import datetime as dt
import json

import pytest
from _fake_redis import FakeRedis

from forecast.cli import main
from forecast.extract import extract_daily_sales_dataframe, read_paid_series

AS_OF = dt.datetime(2026, 11, 10, 2, 45, tzinfo=dt.timezone.utc)


def _paid(units: int, moment: str) -> tuple:
    return ("S", "L", units, dt.datetime.fromisoformat(moment), "PAID", "b1")


@pytest.fixture
def redis_srv():
    srv = FakeRedis()
    yield srv
    srv.stop()


def test_a_sale_after_17_utc_counts_on_the_next_day(tmp_path, write_order_facts):
    """FNJ-25"""
    write_order_facts(
        tmp_path, [_paid(2, "2026-11-07T16:59:00"), _paid(3, "2026-11-07T18:00:00")]
    )
    df = read_paid_series(tmp_path, AS_OF, history_days=90)
    units = {str(d)[:10]: int(u) for d, u in zip(df["date"], df["units"], strict=True)}
    assert units == {"2026-11-07": 2, "2026-11-08": 3, "2026-11-09": 0}


def test_the_forecast_starts_after_the_last_complete_vietnam_day(
    tmp_path, write_order_facts, monkeypatch, redis_srv
):
    """FNJ-26"""
    write_order_facts(
        tmp_path, [_paid(2, "2026-11-09T16:00:00"), _paid(50, "2026-11-09T17:30:00")]
    )
    monkeypatch.setenv("REDIS_URL", redis_srv.url)
    monkeypatch.setenv("INPUT_DIR", str(tmp_path))
    monkeypatch.setenv("AS_OF", "2026-11-09T18:00:00Z")
    assert main(["run"]) == 0
    raw, _ = redis_srv.store[b"fc:v1:seller:S:L"]
    days = json.loads(raw)["daily_forecasts"]
    assert (days[0]["date"], days[-1]["date"]) == ("2026-11-10", "2026-11-23")
    assert {d["p50"] for d in days} == {2.0}
    meta, _ = redis_srv.store[b"fc:v1:meta"]
    assert json.loads(meta)["as_of"] == "2026-11-09T18:00:00+00:00"


@pytest.mark.parametrize("zone", ["", "Z"])
def test_daily_sales_of_raw_facts_use_the_vietnam_date(zone):
    facts = [
        {"seller_id": "S", "listing_id": "L", "quantity": q, "occurred_at": f"{at}{zone}"}
        for q, at in [(2, "2026-11-07T16:59:00"), (3, "2026-11-07T18:00:00")]
    ]
    daily = extract_daily_sales_dataframe(facts)
    assert dict(zip(daily["date"], daily["quantity"], strict=True)) == {
        "2026-11-07": 2,
        "2026-11-08": 3,
    }
