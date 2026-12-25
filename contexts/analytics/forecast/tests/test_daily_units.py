from __future__ import annotations

import datetime as dt

import pytest

from forecast.extract import ConfigError, read_paid_series

AS_OF = dt.datetime(2026, 11, 10, 2, 45, tzinfo=dt.timezone.utc)


def _days_ago(days: int, vietnam_hour: int = 12) -> dt.datetime:
    return dt.datetime(2026, 11, 10, vietnam_hour) - dt.timedelta(days=days, hours=7)


def _series(df) -> dict[tuple[str, str], list[tuple[int, int]]]:
    out: dict[tuple[str, str], list[tuple[int, int]]] = {}
    for row in df.sort_values("date").itertuples():
        days = (AS_OF.date() - row.date.date()).days
        out.setdefault((row.seller_id, row.listing_id), []).append((days, int(row.units)))
    return out


@pytest.mark.parametrize(
    ("lines", "expected"),
    [
        pytest.param(
            [("S", "L", 3, _days_ago(1, 0), "PAID", "b1"), ("S", "L", 4, _days_ago(1, 23), "PAID", "b2")],
            {("S", "L"): [(1, 7)]},
            id="paid lines of one day are added",
        ),
        pytest.param(
            [("S", "L", 3, _days_ago(1), "PAID", "b1"), ("S", "L", 5, _days_ago(1), "PENDING", "b2")],
            {("S", "L"): [(1, 3)]},
            id="a pending line is not added",
        ),
        pytest.param(
            [("S1", "L", 3, _days_ago(1), "PAID", "b1"), ("S2", "L", 4, _days_ago(1), "PAID", "b2")],
            {("S1", "L"): [(1, 3)], ("S2", "L"): [(1, 4)]},
            id="two sellers have two series",
        ),
        pytest.param(
            [("S", "L", 2, _days_ago(5), "PAID", "b1"), ("S", "L", 6, _days_ago(1), "PAID", "b2")],
            {("S", "L"): [(5, 2), (4, 0), (3, 0), (2, 0), (1, 6)]},
            id="days without a sale are zero",
        ),
    ],
)
def test_units_are_summed_per_seller_listing_and_day(
    tmp_path, write_order_facts, lines, expected
):
    write_order_facts(tmp_path, lines)
    assert _series(read_paid_series(tmp_path, AS_OF, history_days=90)) == expected


def test_the_window_starts_history_days_before_as_of(tmp_path, write_order_facts):
    write_order_facts(
        tmp_path,
        [
            ("S", "L", 9, _days_ago(6, 23), "PAID", "b1"),
            ("S", "L", 2, _days_ago(5, 0), "PAID", "b2"),
            ("S", "L", 6, _days_ago(1), "PAID", "b3"),
        ],
    )
    series = _series(read_paid_series(tmp_path, AS_OF, history_days=5))
    assert series == {("S", "L"): [(5, 2), (4, 0), (3, 0), (2, 0), (1, 6)]}


def test_a_file_that_is_not_parquet_is_a_configuration_error(tmp_path):
    (tmp_path / "order_facts.parquet").write_text("seller_id,listing_id\n")
    with pytest.raises(ConfigError, match="unreadable order_facts.parquet"):
        read_paid_series(tmp_path, AS_OF, history_days=90)
