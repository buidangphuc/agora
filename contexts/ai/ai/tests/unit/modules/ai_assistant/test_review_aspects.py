import pytest

from app.modules.business.ai_assistant.reviews import ReviewSummarizer
from app.modules.business.ai_assistant.schemas import (
    ReviewItem,
    SummarizeReviewsRequest,
)


def _aspects(comment: str, rating: int) -> list[str]:
    reply = ReviewSummarizer().summarize(
        SummarizeReviewsRequest(reviews=[ReviewItem(rating=rating, comment=comment)])
    )
    return reply.pros + reply.cons


@pytest.mark.parametrize(
    ("comment", "aspects"),
    [
        ("Giao hàng chậm", ["Giao hàng & đóng gói"]),
        ("giao hang cham", ["Giao hàng & đóng gói"]),
        ("Dùng để đặt trên bàn, có lỗi", ["Chất lượng sản phẩm"]),
        ("Giá chát", ["Giá cả"]),
    ],
)
def test_a_review_names_only_the_aspects_it_mentions(comment: str, aspects: list[str]):
    assert _aspects(comment, 1) == aspects


def test_a_pink_colour_is_not_a_broken_product():
    assert "Chất lượng sản phẩm" not in _aspects("Màu hồng xinh", 5)


def test_an_order_typed_without_accents_is_not_a_high_price():
    assert _aspects("dat hang hai lan", 5) == ["Được khách hàng đánh giá tích cực"]
