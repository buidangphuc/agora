import json
from pathlib import Path

from app.modules.business.ai_assistant.classifier import classify_feature
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.guard import DEFAULT_GUARD_CONFIG
from app.modules.business.ai_assistant.schemas import ProductCard
from scripts import generate_cases, run_eval

SHARED = (
    Path(__file__).parents[7] / "contracts" / "testdata" / "assistant-features.json"
)


def _features() -> list[str]:
    return json.loads(SHARED.read_text(encoding="utf-8"))


def test_the_guard_and_the_two_scripts_hold_the_shared_features() -> None:
    assert list(DEFAULT_GUARD_CONFIG) == _features()
    assert list(run_eval.FEATURES) == _features()
    assert list(generate_cases.FEATURES) == _features()


def test_the_classifier_answers_with_the_shared_features() -> None:
    grounded = GroundedCards(
        cards=[ProductCard(listing_id="l1", title="Áo", price=1, currency="VND")]
    )
    messages = ("giá bao nhiêu", "còn hàng không", "đổi trả", "có cod không", "chào")
    answered = {classify_feature(message, grounded) for message in messages}
    assert answered == set(_features())
