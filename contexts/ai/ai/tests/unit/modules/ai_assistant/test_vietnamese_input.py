import pytest

from app.modules.business.ai_assistant.copilot import _generate_smart_replies
from app.modules.business.ai_assistant.reviews import ReviewSummarizer
from app.modules.business.ai_assistant.schemas import (
    ReviewItem,
    SummarizeReviewsRequest,
)
from app.modules.business.ai_assistant.shopping import _build_suggested_followups


def _aspects(comment: str, rating: int) -> list[str]:
    reply = ReviewSummarizer().summarize(
        SummarizeReviewsRequest(reviews=[ReviewItem(rating=rating, comment=comment)])
    )
    return reply.pros + reply.cons


def test_questions_with_the_letter_d_reach_their_replies():
    greeting = _generate_smart_replies("Xin chào", None)
    returns = _generate_smart_replies("Hàng có được đổi trả không shop?", None)
    offers = _generate_smart_replies("Có ưu đãi gì không shop", None)

    assert returns == _generate_smart_replies("bao hanh", None)
    assert offers == _generate_smart_replies("voucher", None)
    assert greeting not in (returns, offers)


@pytest.mark.parametrize(
    ("comment", "aspect"),
    [
        ("Đẹp lắm", "Mẫu mã & thiết kế"),
        ("Đúng mô tả", "Đúng mô tả"),
        ("Đắt quá", "Giá cả"),
        ("Đóng gói cẩn thận", "Giao hàng & đóng gói"),
    ],
)
def test_review_words_with_the_letter_d_name_their_aspect(comment: str, aspect: str):
    assert _aspects(comment, 5) == [aspect]


def test_a_phone_question_gets_the_phone_followups():
    phone = _build_suggested_followups("Điện thoại Samsung")
    assert phone == _build_suggested_followups("tai nghe")
    assert phone != _build_suggested_followups("xyz")


def test_a_versatile_bottle_does_not_get_the_skin_followups():
    assert _build_suggested_followups("bình đa năng") == _build_suggested_followups(
        "xyz"
    )
