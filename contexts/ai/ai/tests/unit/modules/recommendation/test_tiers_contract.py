import json
from pathlib import Path
from typing import get_args

from app.modules.business.recommendation.placements import Strategy
from app.modules.business.recommendation.schemas import SERVING_FALLBACK

SHARED = (
    Path(__file__).parents[7] / "contracts" / "testdata" / "recommendation-tiers.json"
)


def test_the_tiers_are_those_that_analytics_reads():
    rows = json.loads(SHARED.read_text(encoding="utf-8"))
    ladder = {
        "popular" if strategy == "global_popular" else strategy
        for strategy in get_args(Strategy)
    }
    assert {row["tier"] for row in rows} == ladder | {SERVING_FALLBACK}
    assert {row["tier"] for row in rows if row["fallback"]} == {
        "popular",
        SERVING_FALLBACK,
    }
