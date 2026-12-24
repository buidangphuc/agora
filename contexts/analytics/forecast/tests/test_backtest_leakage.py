from __future__ import annotations

import datetime as dt

import numpy as np
import pytest
from _selection_fixtures import AS_OF, make_series, seasonal_noisy

from forecast import selection
from forecast.config import Settings
from forecast.features import training_rows

SETTINGS = Settings(horizon_days=14, min_history_days_for_ml=14, backtest_days=14)


class Recorder:
    def __init__(self, seen, name):
        self.seen, self.name = seen, name

    def fit(self, histories, end):
        self.seen.append((self.name, "fit", [list(h) for h in histories], end))
        return self

    def forecast(self, history, start, horizon):
        self.seen.append((self.name, "forecast", list(history), start))
        return {q: [1.0] * horizon for q in ("p10", "p50", "p90")}

    def forecast_series(self, history, horizon):
        self.seen.append((self.name, "forecast", list(history), None))
        return {q: [2.0] * horizon for q in ("p10", "p50", "p90")}


def _backtest_inputs(monkeypatch, listings):
    seen = []
    monkeypatch.setattr(selection, "GlobalQuantileLGBM", lambda *_: Recorder(seen, "lgbm"))
    monkeypatch.setattr(
        selection, "SeasonalNaiveQuantileForecaster", lambda **_: Recorder(seen, "baseline")
    )
    frame = make_series(listings)
    histories = {k: g["units"].to_numpy(dtype=float) for k, g in frame.groupby(["seller_id", "listing_id"])}
    wapes = selection._backtest(histories, AS_OF.date(), SETTINGS)
    return seen, wapes


def test_the_held_out_days_never_reach_a_model_of_the_backtest(monkeypatch):
    listings = {("S", f"L{i}"): seasonal_noisy(60, i) for i in range(3)}
    changed = {k: v[:-14] + [u + 1000 for u in v[-14:]] for k, v in listings.items()}

    seen, wapes = _backtest_inputs(monkeypatch, listings)
    seen_after, wapes_after = _backtest_inputs(monkeypatch, changed)

    assert {(name, call) for name, call, *_ in seen} == {
        ("lgbm", "fit"), ("lgbm", "forecast"), ("baseline", "forecast"),
    }
    assert seen_after == seen
    assert wapes_after != wapes


@pytest.mark.parametrize("day", [14, 20, 39])
def test_a_training_row_depends_only_on_the_days_before_it(day):
    end = dt.date(2026, 11, 10)
    history = np.array(seasonal_noisy(40, 3))
    later = history.copy()
    later[day:] += 1000
    earlier = history.copy()
    earlier[day - 1] += 1000

    rows, targets = training_rows(history, end, 14)
    assert len(rows) == len(targets) == 26
    assert training_rows(later, end, 14)[0][day - 14] == rows[day - 14]
    assert training_rows(earlier, end, 14)[0][day - 14] != rows[day - 14]
    assert targets[day - 14] == history[day]
