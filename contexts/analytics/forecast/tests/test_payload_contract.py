from __future__ import annotations

import datetime as dt
import json
from pathlib import Path

import pytest
from _fake_redis import FakeRedis

from forecast.cli import main

GOLDEN = Path(__file__).parent / "golden/listing_forecast.json"


def shape(value):
    if isinstance(value, dict):
        return {key: shape(item) for key, item in value.items()}
    if isinstance(value, list):
        return [shape(item) for item in value]
    return type(value).__name__


@pytest.fixture
def redis_srv():
    srv = FakeRedis()
    yield srv
    srv.stop()


def test_listing_payload_matches_the_shared_golden(
    write_order_facts, redis_srv, monkeypatch, tmp_path
):
    last = dt.datetime(2026, 11, 9, 10)
    write_order_facts(
        tmp_path / "in",
        [
            ("S1", "L1", 2 + k % 3, last - dt.timedelta(days=k), "PAID", "buyer-1")
            for k in range(30)
        ],
    )
    monkeypatch.setenv("REDIS_URL", redis_srv.url)
    monkeypatch.setenv("INPUT_DIR", str(tmp_path / "in"))
    monkeypatch.setenv("AS_OF", "2026-11-10T02:45:00Z")
    assert main(["run"]) == 0

    golden = json.loads(GOLDEN.read_text())
    (key,) = redis_srv.keys("fc:v1:seller:")
    assert key == golden["key"]
    payload, expected = json.loads(redis_srv.store[key.encode()][0]), golden["value"]
    assert shape(payload) == shape(expected)
    for field in ("seller_id", "listing_id", "model_version", "is_cold_start"):
        assert payload[field] == expected[field], field
    assert [d["date"] for d in payload["daily_forecasts"]] == [
        d["date"] for d in expected["daily_forecasts"]
    ]
    for written in (payload, expected):
        assert dt.datetime.fromisoformat(written["generated_at"]).utcoffset() == dt.timedelta(0)
