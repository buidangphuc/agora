import pytest

from app.modules.business.ai_assistant.classifier import classify_feature
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.schemas import ProductCard

FEATURES = {"price", "stock", "returns", "cod", "general"}


def _cards(n: int = 2) -> GroundedCards:
    return GroundedCards(
        cards=[
            ProductCard(listing_id=f"l-{i}", title=f"Giày {i}", price=450000 + i)
            for i in range(n)
        ]
    )


def test_price_question_with_cards_is_price():
    """Scenario: A price question is classified as price."""
    assert classify_feature("giá bao nhiêu", _cards()) == "price"


def test_cod_keyword_wins_over_price():
    """Scenario: A cash on delivery keyword wins over price."""
    assert classify_feature("ship COD giá bao nhiêu", _cards()) == "cod"


def test_cod_is_case_insensitive():
    """Scenario: A cash on delivery keyword wins over price."""
    assert classify_feature("ship cod giá bao nhiêu", _cards()) == "cod"


def test_returns_wins_over_stock_and_price():
    """Scenario: precedence cod, returns, stock, price, general."""
    msg = "còn hàng không, giá bao nhiêu, đổi trả được không"
    assert classify_feature(msg, _cards()) == "returns"


def test_stock_wins_over_price():
    """Scenario: precedence cod, returns, stock, price, general."""
    assert classify_feature("còn hàng không, giá bao nhiêu", _cards()) == "stock"


def test_no_match_without_cards_is_general():
    """Scenario: No grounding match is general."""
    assert classify_feature("xin chào bạn", GroundedCards()) == "general"


def test_grounding_failure_is_general():
    """Scenario: Grounding failure is classified general."""
    assert classify_feature("xin chào bạn", GroundedCards(failed=True)) == "general"
    assert classify_feature("giá bao nhiêu", GroundedCards(failed=True)) == "general"
    assert classify_feature("giá bao nhiêu", GroundedCards()) == "general"


@pytest.mark.parametrize(
    "message",
    ["giá bao nhiêu", "ship COD", "đổi trả thế nào", "còn hàng không", "xin chào"],
)
def test_always_exactly_one_known_feature(message):
    """Scenario: A cash on delivery reply carries a single feature tag."""
    result = classify_feature(message, _cards())
    assert isinstance(result, str)
    assert result in FEATURES
