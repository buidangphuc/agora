from loguru import logger

from app.core.text import has_phrase
from app.modules.business.ai_assistant.schemas import (
    ReviewItem,
    ReviewSentiment,
    SummarizeReviewsRequest,
    SummarizeReviewsResponse,
)
from app.modules.business.ai_assistant.texts.catalog import text
from app.modules.business.ai_assistant.texts.keys import TextKey

REVIEW_ASPECTS: list[tuple[TextKey, tuple[str, ...]]] = [
    (
        TextKey.ASPECT_QUALITY,
        ("chất lượng", "bền", "chắc chắn", "xịn", "tốt", "tệ", "kém", "hỏng", "lỗi"),
    ),
    (
        TextKey.ASPECT_DELIVERY,
        ("giao", "ship", "vận chuyển", "đóng gói", "gói", "nhanh", "chậm", "lâu"),
    ),
    (TextKey.ASPECT_PRICE, ("giá", "rẻ", "đắt", "hợp lý", "đáng tiền")),
    (
        TextKey.ASPECT_SERVICE,
        ("dịch vụ", "shop", "tư vấn", "nhiệt tình", "phản hồi", "chăm sóc", "thái độ"),
    ),
    (
        TextKey.ASPECT_DESIGN,
        ("mẫu mã", "đẹp", "màu sắc", "thiết kế", "form", "kiểu dáng", "xấu"),
    ),
    (
        TextKey.ASPECT_AS_DESCRIBED,
        (
            "đúng mô tả",
            "giống hình",
            "như hình",
            "chuẩn",
            "sai mô tả",
            "khác hình",
            "không giống",
        ),
    ),
]
_ACCENTED_ONLY = frozenset({"hỏng", "đắt"})


class ReviewSummarizer:
    def summarize(self, request: SummarizeReviewsRequest) -> SummarizeReviewsResponse:
        reviews = request.reviews
        logger.info(
            "summarize_reviews.generate listing_id={} count={}",
            request.listing_id,
            len(reviews),
        )

        if not reviews:
            return SummarizeReviewsResponse(
                summary=text(TextKey.REVIEWS_NONE),
                pros=[],
                cons=[],
                sentiment=ReviewSentiment.UNKNOWN,
            )

        rated = [r.rating for r in reviews if 1 <= r.rating <= 5]
        avg = sum(rated) / len(rated) if rated else 0.0
        has_pos = any(r.rating >= 4 for r in reviews)
        has_neg = any(1 <= r.rating <= 2 for r in reviews)

        pros = _extract_review_aspects(reviews, positive=True)
        cons = _extract_review_aspects(reviews, positive=False)
        if has_pos and not pros:
            pros = [text(TextKey.REVIEWS_SOME_PRAISE)]
        if has_neg and not cons:
            cons = [text(TextKey.REVIEWS_SOME_COMPLAINT)]

        sentiment = _review_sentiment(avg, has_pos=has_pos, has_neg=has_neg)
        summary = _build_review_summary(len(reviews), avg, sentiment, pros, cons)

        return SummarizeReviewsResponse(
            summary=summary,
            pros=pros,
            cons=cons,
            sentiment=sentiment,
        )


def _extract_review_aspects(reviews: list[ReviewItem], *, positive: bool) -> list[str]:
    # Positive aspects come from >=4 star reviews, negatives from <=2 star.
    matched: set[TextKey] = set()
    for review in reviews:
        if positive and review.rating < 4:
            continue
        if not positive and not (1 <= review.rating <= 2):
            continue
        for label, keywords in REVIEW_ASPECTS:
            if has_phrase(review.comment, keywords, accented_only=_ACCENTED_ONLY):
                matched.add(label)
    # Preserve the stable REVIEW_ASPECTS order for deterministic output.
    return [text(label) for label, _ in REVIEW_ASPECTS if label in matched]


def _review_sentiment(avg: float, *, has_pos: bool, has_neg: bool) -> ReviewSentiment:
    if has_pos and has_neg:
        return ReviewSentiment.MIXED
    if avg >= 3.5:
        return ReviewSentiment.POSITIVE
    if avg <= 2.5 and avg > 0:
        return ReviewSentiment.NEGATIVE
    return ReviewSentiment.NEUTRAL


def _build_review_summary(
    count: int,
    avg: float,
    sentiment: ReviewSentiment,
    pros: list[str],
    cons: list[str],
) -> str:
    verdicts = {
        ReviewSentiment.UNKNOWN: TextKey.REVIEWS_UNRATED,
        ReviewSentiment.POSITIVE: TextKey.REVIEWS_POSITIVE,
        ReviewSentiment.NEGATIVE: TextKey.REVIEWS_NEGATIVE,
        ReviewSentiment.MIXED: TextKey.REVIEWS_MIXED,
        ReviewSentiment.NEUTRAL: TextKey.REVIEWS_NEUTRAL,
    }

    parts = [
        text(
            TextKey.REVIEWS_SUMMARY,
            count=count,
            average=avg,
            verdict=text(verdicts[sentiment]),
        )
    ]
    if pros:
        parts.append(text(TextKey.REVIEWS_TOP_PRAISE, aspect=pros[0]))
    if cons:
        parts.append(text(TextKey.REVIEWS_TOP_COMPLAINT, aspect=cons[0]))
    return " ".join(parts)
