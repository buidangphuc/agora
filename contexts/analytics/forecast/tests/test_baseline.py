from __future__ import annotations

import pandas as pd
import pytest

from forecast.models.baseline import SeasonalNaiveQuantileForecaster


def _forecast(values: list[float], horizon: int) -> dict[str, list[float]]:
    return SeasonalNaiveQuantileForecaster().forecast_series(pd.Series(values, dtype=float), horizon)


@pytest.mark.parametrize(
    "history",
    [
        pytest.param([1, 2, 3, 4, 5, 6, 7], id="one week"),
        pytest.param([9, 9, 9, 9, 9, 9, 9, 1, 2, 3, 4, 5, 6, 7], id="only the last week counts"),
    ],
)
def test_each_day_repeats_the_same_weekday_of_the_last_week(history):
    assert _forecast(history, 9)["p50"] == [1, 2, 3, 4, 5, 6, 7, 1, 2]


@pytest.mark.parametrize(
    ("history", "band"),
    [
        pytest.param([2, 4], (1.72, 3.0, 4.28), id="mean and spread of a short history"),
        pytest.param([10], (6.16, 10.0, 13.84), id="one day has a spread of 30 percent"),
        pytest.param([0] * 7, (0.0, 0.0, 0.64), id="the spread floor is half a unit and p10 is not negative"),
        pytest.param([500] + [3] * 28, (2.36, 3.0, 3.64), id="a spike 29 days ago does not widen the band"),
        pytest.param([], (0.0, 0.0, 0.0), id="no history"),
    ],
)
def test_the_band_follows_the_recent_spread(history, band):
    forecast = _forecast(history, 3)
    assert {q: set(v) for q, v in forecast.items()} == dict(zip(("p10", "p50", "p90"), ({b} for b in band)))
    assert {len(v) for v in forecast.values()} == {3}
