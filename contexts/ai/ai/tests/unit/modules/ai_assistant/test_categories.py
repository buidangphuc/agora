import json
from pathlib import Path

from app.modules.business.ai_assistant.listing import CATEGORIES, KEYWORDS

SHARED = Path(__file__).parents[7] / "contracts" / "testdata" / "categories.json"


def test_the_categories_are_those_of_the_listing_service():
    rows = json.loads(SHARED.read_text(encoding="utf-8"))
    assert {row["id"]: row["name"] for row in rows} == CATEGORIES


def test_every_suggested_category_exists():
    assert set(KEYWORDS) <= set(CATEGORIES)
