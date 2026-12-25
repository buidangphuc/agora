from __future__ import annotations

import pytest
from _selection_fixtures import AS_OF, make_series, seasonal_noisy

from forecast import selection
from forecast.config import Settings
from forecast.selection import select_and_forecast

SETTINGS = Settings(horizon_days=14, min_history_days_for_ml=14, backtest_days=14)


def by_listing(result):
    return {p["listing_id"]: p for p in result["payloads"]}


def test_a_listing_with_exactly_the_minimum_history_is_not_a_cold_start():
    days = {"D13": 13, "D14": 14, "D15": 15}
    series = make_series({("S", name): seasonal_noisy(n, n) for name, n in days.items()})
    result = select_and_forecast(series, AS_OF, SETTINGS)
    cold = {name: p["is_cold_start"] for name, p in by_listing(result).items()}
    assert cold == {"D13": True, "D14": False, "D15": False}
    assert result["cold_starts"] == 1


def test_one_day_short_of_the_holdout_gives_no_backtest_and_the_baseline():
    result = select_and_forecast(make_series({("S", "A"): seasonal_noisy(27, 1)}), AS_OF, SETTINGS)
    assert (result["wape"], result["baseline_wape"]) == (None, None)
    assert result["model_version"] == "seasonal_naive_v1"
    payload = by_listing(result)["A"]
    assert payload["model_version"] == "seasonal_naive_v1"
    assert payload["is_cold_start"] is False


def test_the_backtest_trains_on_listings_with_minimum_history_before_the_holdout(monkeypatch):
    fits = []

    class Recorder:
        def __init__(self, min_history):
            pass

        def fit(self, histories, end):
            fits.append([h.tolist() for h in histories])
            return self

        def forecast(self, history, end, horizon):
            return {q: [1e6] * horizon for q in ("p10", "p50", "p90")}

    monkeypatch.setattr(selection, "GlobalQuantileLGBM", Recorder)
    units = {name: seasonal_noisy(n, n) for name, n in {"D27": 27, "D28": 28, "D84": 84}.items()}
    select_and_forecast(make_series({("S", k): v for k, v in units.items()}), AS_OF, SETTINGS)
    assert fits == [[units["D28"][:14], units["D84"][:70]]]


@pytest.mark.parametrize("days", [20, 40])
def test_the_row_order_does_not_change_the_forecast(days):
    series = make_series({("S", name): seasonal_noisy(days, i) for i, name in enumerate("AB")})
    shuffled = series.sample(frac=1.0, random_state=3)
    assert shuffled["date"].tolist() != series["date"].tolist()

    def outcome(rows):
        result = select_and_forecast(rows, AS_OF, SETTINGS)
        forecasts = {k: p["daily_forecasts"] for k, p in by_listing(result).items()}
        return result["model_version"], result["wape"], result["baseline_wape"], forecasts

    assert outcome(shuffled) == outcome(series)
