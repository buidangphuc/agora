from __future__ import annotations

import pytest

from forecast.evals.backtest import compute_wape


@pytest.mark.parametrize(
    ("actuals", "forecast", "expected"),
    [
        pytest.param([10, 20, 30, 40], [12, 18, 33, 38], 0.09, id="errors over the sum of actuals"),
        pytest.param([10, 10], [12, 8], 0.2, id="opposite errors do not cancel"),
        pytest.param([10], [0], 1.0, id="nothing forecast"),
        pytest.param([10], [30], 2.0, id="above one"),
        pytest.param([3, 0, 7], [3, 0, 7], 0.0, id="exact"),
        pytest.param([0, 0], [0, 0], 0.0, id="no sales, none forecast"),
        pytest.param([0, 0], [3, 0], 1.0, id="no sales, some forecast"),
    ],
)
def test_wape_is_the_absolute_error_over_the_actual_total(actuals, forecast, expected):
    assert compute_wape(actuals, forecast) == pytest.approx(expected)
