from __future__ import annotations

import datetime as dt
import json

import pytest
from _fake_redis import FakeRedis

from forecast.cli import main
from forecast.extract import read_paid_series

AS_OF = dt.datetime(2026, 11, 10, 2, 45, tzinfo=dt.timezone.utc)


def _row(listing: str, units: int, day: str, status: str = "PAID") -> tuple:
    return ("S", listing, units, dt.datetime.fromisoformat(f"{day}T12:00:00"), status, "b1")


def _units(input_dir, listing: str) -> dict[str, int]:
    df = read_paid_series(input_dir, AS_OF, history_days=90)
    rows = df[df["listing_id"] == listing]
    return {str(d)[:10]: int(u) for d, u in zip(rows["date"], rows["units"], strict=True)}


@pytest.fixture
def redis_srv():
    srv = FakeRedis()
    yield srv
    srv.stop()


@pytest.mark.parametrize("status", ["CANCELLED", "REFUNDED"])
def test_cancel_lowers_the_sale_day(tmp_path, write_order_facts, status):
    """FNJ-22"""
    write_order_facts(
        tmp_path,
        [
            _row("L", 3, "2026-11-08"),
            _row("L", 2, "2026-11-08"),
            _row("L", -2, "2026-11-08", status),
            _row("L", 4, "2026-11-09"),
        ],
    )
    assert _units(tmp_path, "L") == {"2026-11-08": 3, "2026-11-09": 4}


def test_a_day_is_never_negative(tmp_path, write_order_facts):
    """FNJ-23"""
    write_order_facts(
        tmp_path,
        [
            _row("L", -2, "2026-11-05", "CANCELLED"),
            _row("L", 1, "2026-11-06"),
            _row("L", 1, "2026-11-07"),
            _row("L", -2, "2026-11-07", "CANCELLED"),
            _row("L", -2, "2026-11-08", "CANCELLED"),
            _row("L", 2, "2026-11-09"),
        ],
    )
    assert _units(tmp_path, "L") == {
        "2026-11-06": 1,
        "2026-11-07": 0,
        "2026-11-08": 0,
        "2026-11-09": 2,
    }


def test_a_partial_refund_keeps_the_units(tmp_path, write_order_facts):
    write_order_facts(
        tmp_path, [_row("L", 2, "2026-11-09"), _row("L", 0, "2026-11-09", "REFUNDED")]
    )
    assert _units(tmp_path, "L") == {"2026-11-09": 2}


def test_fully_cancelled_listing_has_no_series(
    tmp_path, write_order_facts, monkeypatch, redis_srv, capsys
):
    """FNJ-24"""
    write_order_facts(
        tmp_path,
        [
            _row("KEPT", 3, "2026-11-08"),
            _row("GONE", 1, "2026-11-08"),
            _row("GONE", -1, "2026-11-08", "CANCELLED"),
        ],
    )
    monkeypatch.setenv("REDIS_URL", redis_srv.url)
    monkeypatch.setenv("INPUT_DIR", str(tmp_path))
    monkeypatch.setenv("AS_OF", "2026-11-10T02:45:00Z")
    assert main(["run"]) == 0
    assert set(redis_srv.keys()) == {"fc:v1:seller:S:KEPT", "fc:v1:meta"}
    summary = json.loads(capsys.readouterr().out)
    assert (summary["listings"], summary["cold_starts"]) == (1, 1)


def test_the_job_forecasts_the_net_units_and_skips_a_cancelled_listing(
    tmp_path, write_order_facts, monkeypatch, redis_srv
):
    write_order_facts(
        tmp_path,
        [
            _row("L", 3, "2026-11-09"),
            _row("L", 2, "2026-11-09"),
            _row("L", -2, "2026-11-09", "CANCELLED"),
            _row("GONE", 1, "2026-11-09"),
            _row("GONE", -1, "2026-11-09", "CANCELLED"),
        ],
    )
    monkeypatch.setenv("REDIS_URL", redis_srv.url)
    monkeypatch.setenv("INPUT_DIR", str(tmp_path))
    monkeypatch.setenv("AS_OF", "2026-11-10T02:45:00Z")
    assert main(["run"]) == 0
    assert set(redis_srv.keys()) == {"fc:v1:seller:S:L", "fc:v1:meta"}
    days = json.loads(redis_srv.store[b"fc:v1:seller:S:L"][0])["daily_forecasts"]
    assert len(days) == 14
    assert {day["p50"] for day in days} == {3.0}
