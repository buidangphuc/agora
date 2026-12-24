from __future__ import annotations

import datetime as dt
import json
from pathlib import Path

import duckdb
import pytest

from forecast.extract import read_paid_series

SCHEMAS = Path(__file__).parents[2] / "analytics/internal/export/testdata/export_schemas.json"
EXPORTED = json.loads(SCHEMAS.read_text())["order_facts.parquet"]
AS_OF = dt.datetime(2026, 11, 10, 2, 45, tzinfo=dt.timezone.utc)


def _columns(path):
    described = duckdb.execute(f"DESCRIBE SELECT * FROM read_parquet('{path}')").fetchall()
    return {name: kind for name, kind, *_ in described}


@pytest.fixture
def order_facts(tmp_path, write_order_facts):
    day = dt.datetime(2026, 11, 8, 12)
    return write_order_facts(
        tmp_path, [("S", "L", 3, day, "PAID", "b1"), ("S", "L", -1, day, "CANCELLED", "b1")]
    )


def test_the_fixture_columns_have_the_exported_types(order_facts):
    written = _columns(order_facts)
    assert written == {name: EXPORTED.get(name) for name in written}


def test_the_daily_units_are_read_from_a_file_in_the_exported_schema(order_facts):
    given = _columns(order_facts)
    columns = ", ".join(
        name if name in given else f'CAST(NULL AS {kind}) AS "{name}"' for name, kind in EXPORTED.items()
    )
    with duckdb.connect() as con:
        con.execute(f"CREATE TABLE exported AS SELECT {columns} FROM read_parquet('{order_facts}')")
        con.execute(f"COPY exported TO '{order_facts}' (FORMAT PARQUET)")
    assert _columns(order_facts) == EXPORTED

    series = read_paid_series(order_facts.parent, AS_OF, history_days=90)

    assert [(str(d.date()), u) for d, u in zip(series["date"], series["units"], strict=True)] == [
        ("2026-11-08", 2),
        ("2026-11-09", 0),
    ]
