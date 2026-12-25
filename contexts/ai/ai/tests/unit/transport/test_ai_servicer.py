"""AIService servicer: scopes, seller rule, proto mapping and error mapping, over a real channel."""

from __future__ import annotations

import re
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager

import grpc
import pytest
from loguru import logger

from app.core.errors import ServiceUnavailableError
from app.modules.business.ai_assistant.comparables import PriceSuggestion
from app.modules.business.ai_assistant.factory import build_ai_assistant_services
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.schemas import ProductCard
from app.modules.business.listing_screen.mock import MockScreenService
from app.modules.business.listing_screen.ports import ScreenResult, ScreenVerdict
from app.modules.business.tag_classifier.service import TagClassifierService
from app.transport.grpc._pb.platform.ai.v1 import ai_pb2, ai_pb2_grpc
from app.transport.grpc._pb.platform.listing.v1 import listing_pb2
from app.transport.grpc.server import build_grpc_server
from app.transport.grpc.servicers.ai import ai_service_registration
from tests.factories import allow_all_limiter

_MARKER = "screen-review-marker"
_MARKER_SCREEN = MockScreenService(_MARKER)


class _RecordingScreen:
    """Fake ScreenService at the backend boundary; optionally fails."""

    def __init__(self, *, fail: bool = False) -> None:
        self.calls = 0
        self._fail = fail

    async def screen(self, *, title, description, listing_id="", category_id=""):
        self.calls += 1
        if self._fail:
            raise ServiceUnavailableError("provider down")
        return ScreenResult(ScreenVerdict.ALLOW, [], "llm_router")


def _md(principal_id: str = "u1", *scopes: str, ptype: str = "user"):
    return (
        ("x-principal-id", principal_id),
        ("x-principal-type", ptype),
        ("x-principal-scopes", ",".join(scopes)),
    )


@asynccontextmanager
async def _serving(
    *,
    require_ai_use: bool = False,
    screen: object | None = None,
    grounding: object | None = None,
    comparables: object | None = None,
) -> AsyncIterator[ai_pb2_grpc.AIServiceStub]:
    services = build_ai_assistant_services(grounding=grounding, comparables=comparables)
    server = build_grpc_server(
        registrations=(
            ai_service_registration(
                services,
                TagClassifierService(store=None),
                screen=screen if screen is not None else _MARKER_SCREEN,
                require_ai_use=require_ai_use,
            ),
        ),
        rate_limiter=allow_all_limiter(),
    )
    port = server.add_insecure_port("127.0.0.1:0")
    await server.start()
    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            yield ai_pb2_grpc.AIServiceStub(channel)
    finally:
        await server.stop(None)


async def _fails(call) -> grpc.aio.AioRpcError:
    with pytest.raises(grpc.aio.AioRpcError) as exc:
        await call
    return exc.value


def test_only_shopping_assistant_is_rate_limited():
    registration = ai_service_registration(
        build_ai_assistant_services(),
        TagClassifierService(store=None),
        screen=_MARKER_SCREEN,
        require_ai_use=False,
    )

    assert registration.service_name == "platform.ai.v1.AIService"
    assert registration.rate_limited_methods == frozenset(
        {"/platform.ai.v1.AIService/ShoppingAssistant"}
    )


async def test_shopping_assistant_maps_cards_and_followups():
    cards = [
        ProductCard(
            listing_id=f"l-{i}",
            title=f"Tai nghe {i}",
            price=100000 + i,
            rating_text="4.5/5 (3 đánh giá)",
        )
        for i in range(2)
    ]
    async with _serving(grounding=_FakeGrounding(GroundedCards(cards=cards))) as stub:
        reply = await stub.ShoppingAssistant(
            ai_pb2.ShoppingAssistantRequest(
                message="tai nghe bluetooth", user_id="b1", previous_context=["hi"]
            ),
            metadata=_md("b1"),
        )

    assert reply.reply_text
    assert [c.listing_id for c in reply.product_cards] == ["l-0", "l-1"]
    card = reply.product_cards[0]
    assert card.listing_id and card.title and card.price > 0
    assert card.currency == "VND"
    assert list(reply.suggested_followups)


async def test_shopping_assistant_requires_ai_use_when_flag_on():
    async with _serving(require_ai_use=True) as stub:
        request = ai_pb2.ShoppingAssistantRequest(message="tai nghe")
        error = await _fails(stub.ShoppingAssistant(request, metadata=_md("b1")))
        assert error.code() == grpc.StatusCode.PERMISSION_DENIED
        assert error.details() == "insufficient_scope: missing ['ai:use']"

        reply = await stub.ShoppingAssistant(request, metadata=_md("b1", "ai:use"))
        assert reply.reply_text


class _FakeComparables:
    def __init__(self) -> None:
        self.sellers: list[str] = []

    async def suggest(self, title: str, *, category_id: str, seller_id: str):
        self.sellers.append(seller_id)
        return PriceSuggestion(low=110_000, high=130_000, count=6)


async def test_magic_listing_maps_fields():
    comparables = _FakeComparables()
    async with _serving(comparables=comparables) as stub:
        reply = await stub.MagicListing(
            ai_pb2.MagicListingRequest(title_hint="áo thun nam"),
            metadata=_md("s1", "listing.write"),
        )

    assert reply.generated_title
    assert reply.generated_description
    assert reply.suggested_category_id
    assert (reply.suggested_price_min, reply.suggested_price_max) == (110_000, 130_000)
    assert reply.comparable_count == 6
    assert comparables.sellers == ["s1"]
    assert list(reply.highlight_tags)


async def test_magic_listing_missing_scope_is_permission_denied():
    async with _serving() as stub:
        error = await _fails(
            stub.MagicListing(
                ai_pb2.MagicListingRequest(title_hint="áo thun"),
                metadata=_md("s1", "listing.read"),
            )
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert error.details() == "insufficient_scope: missing ['listing.write']"


async def test_magic_listing_short_title_is_invalid_argument_naming_field_only():
    async with _serving() as stub:
        error = await _fails(
            stub.MagicListing(
                ai_pb2.MagicListingRequest(title_hint="a"),
                metadata=_md("s1", "listing.write"),
            )
        )

    assert error.code() == grpc.StatusCode.INVALID_ARGUMENT
    assert error.details() == "invalid request: title_hint"


async def test_chat_copilot_maps_quick_replies():
    async with _serving() as stub:
        reply = await stub.ChatCopilot(
            ai_pb2.ChatCopilotRequest(buyer_message="còn hàng không shop?"),
            metadata=_md("s1", "listing.write"),
        )

    assert list(reply.quick_replies)


async def test_chat_copilot_rejects_foreign_seller_id():
    async with _serving() as stub:
        error = await _fails(
            stub.ChatCopilot(
                ai_pb2.ChatCopilotRequest(buyer_message="hi", seller_id="other"),
                metadata=_md("s1", "listing.write"),
            )
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert error.details() == "insufficient_scope: seller_id does not match the caller"


async def test_chat_copilot_allows_own_seller_id():
    async with _serving() as stub:
        reply = await stub.ChatCopilot(
            ai_pb2.ChatCopilotRequest(buyer_message="hi", seller_id="s1"),
            metadata=_md("s1", "listing.write"),
        )

    assert list(reply.quick_replies)


async def test_chat_copilot_admin_may_use_any_seller_id():
    async with _serving() as stub:
        reply = await stub.ChatCopilot(
            ai_pb2.ChatCopilotRequest(buyer_message="hi", seller_id="other"),
            metadata=_md("a1", "listing.write", "admin"),
        )

    assert list(reply.quick_replies)


async def test_summarize_reviews_maps_fields():
    async with _serving() as stub:
        reply = await stub.SummarizeReviews(
            ai_pb2.SummarizeReviewsRequest(
                listing_id="l1",
                reviews=[
                    ai_pb2.ReviewInput(rating=5, comment="rất tốt, giao nhanh"),
                    ai_pb2.ReviewInput(rating=4, comment="chất lượng ổn"),
                ],
            ),
            metadata=_md("u1", "listing.read"),
        )

    assert reply.summary
    assert reply.review_sentiment == ai_pb2.REVIEW_SENTIMENT_POSITIVE


@pytest.mark.parametrize(
    ("ratings", "sentiment"),
    [
        ([5, 1], "REVIEW_SENTIMENT_MIXED"),
        ([3, 3], "REVIEW_SENTIMENT_NEUTRAL"),
        ([1, 2], "REVIEW_SENTIMENT_NEGATIVE"),
        ([], "REVIEW_SENTIMENT_UNSPECIFIED"),
    ],
)
async def test_summarize_reviews_sends_the_sentiment_of_the_contract(
    ratings: list[int], sentiment: str
):
    async with _serving() as stub:
        reply = await stub.SummarizeReviews(
            ai_pb2.SummarizeReviewsRequest(
                reviews=[ai_pb2.ReviewInput(rating=r) for r in ratings]
            ),
            metadata=_md("u1", "listing.read"),
        )

    assert ai_pb2.ReviewSentiment.Name(reply.review_sentiment) == sentiment
    assert reply.sentiment == ""


async def test_summarize_reviews_requires_listing_read():
    async with _serving() as stub:
        error = await _fails(
            stub.SummarizeReviews(
                ai_pb2.SummarizeReviewsRequest(listing_id="l1"),
                metadata=_md("u1", "listing.write"),
            )
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert error.details() == "insufficient_scope: missing ['listing.read']"


def _service_md(*scopes: str):
    return _md("svc", *scopes, ptype="service")


async def test_classify_tags_without_variants_returns_spu_tags():
    async with _serving() as stub:
        reply = await stub.ClassifyTags(
            ai_pb2.ClassifyTagsRequest(
                title="Tai nghe Bluetooth 5.3 chống ồn chủ động, sạc nhanh 65W"
            ),
            metadata=_service_md("ai.classify"),
        )

    by_slug = {tag.slug: tag for tag in reply.tags}
    assert {"bluetooth-5-3", "chong-on-chu-dong-anc"} <= set(by_slug)
    tag = by_slug["bluetooth-5-3"]
    assert (tag.name, tag.facet_group) == ("Bluetooth 5.3", "connectivity")
    assert 0 < tag.confidence <= 1
    assert list(reply.skus) == []


async def test_classify_tags_with_variants_returns_skus_in_request_order():
    async with _serving() as stub:
        reply = await stub.ClassifyTags(
            ai_pb2.ClassifyTagsRequest(
                title="Điện thoại Titan",
                variants=[
                    ai_pb2.ClassifyVariant(variant_id="v2", name="Xanh Titan / 512GB"),
                    ai_pb2.ClassifyVariant(variant_id="v1", name="Đen / 256GB"),
                ],
            ),
            metadata=_service_md("ai.classify"),
        )

    assert [sku.variant_id for sku in reply.skus] == ["v2", "v1"]
    assert {t.slug for t in reply.skus[0].tags} >= {"512gb"}


async def test_classify_tags_accepts_unnamed_and_negative_variants():
    async with _serving() as stub:
        reply = await stub.ClassifyTags(
            ai_pb2.ClassifyTagsRequest(
                title="Điện thoại Titan",
                variants=[
                    ai_pb2.ClassifyVariant(sku_code="X-512GB", price=-1, stock=-5)
                ],
            ),
            metadata=_service_md("ai.classify"),
        )

    assert len(reply.skus) == 1


async def test_classify_tags_user_principal_is_refused():
    async with _serving() as stub:
        error = await _fails(
            stub.ClassifyTags(
                ai_pb2.ClassifyTagsRequest(title="tai nghe"),
                metadata=_md("u1", "ai.classify", ptype="user"),
            )
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert (
        error.details()
        == "insufficient_scope: ClassifyTags is for service principals only"
    )


async def test_classify_tags_requires_the_scope():
    async with _serving() as stub:
        error = await _fails(
            stub.ClassifyTags(
                ai_pb2.ClassifyTagsRequest(title="tai nghe"),
                metadata=_service_md("listing.read"),
            )
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert error.details() == "insufficient_scope: missing ['ai.classify']"


@pytest.mark.parametrize("title", ["", " a ", "x"])
async def test_classify_tags_short_title_is_invalid_argument(title):
    async with _serving() as stub:
        error = await _fails(
            stub.ClassifyTags(
                ai_pb2.ClassifyTagsRequest(title=title),
                metadata=_service_md("ai.classify"),
            )
        )

    assert error.code() == grpc.StatusCode.INVALID_ARGUMENT
    assert error.details() == "invalid argument: title"


def _screen_req(title="Ao thun nam", description="hang moi", listing_id="l1"):
    return ai_pb2.ScreenListingRequest(
        listing_id=listing_id, title=title, description=description, category_id="c1"
    )


async def test_screen_listing_mock_marker_in_title_is_review():
    """Scenario: Mock backend flags a listing containing the marker."""
    async with _serving() as stub:
        reply = await stub.ScreenListing(
            _screen_req(title=f"Ao {_MARKER} nam"),
            metadata=_service_md("ai.classify"),
        )

    assert reply.verdict == ai_pb2.SCREEN_VERDICT_REVIEW
    assert list(reply.reasons) == [listing_pb2.MODERATION_REASON_OTHER]
    assert not reply.unreadable
    assert list(reply.labels) == []
    assert reply.backend == "mock"


class _AnswerScreen:
    def __init__(self, result: ScreenResult) -> None:
        self._result = result

    async def screen(self, *, title, description, listing_id="", category_id=""):
        return self._result


async def test_screen_listing_sends_the_reasons_and_the_unreadable_mark():
    answer = ScreenResult(
        ScreenVerdict.REVIEW,
        ("prohibited_item", "scam"),
        "llm_router",
        unreadable=True,
    )
    async with _serving(screen=_AnswerScreen(answer)) as stub:
        reply = await stub.ScreenListing(
            _screen_req(), metadata=_service_md("ai.classify")
        )

    assert list(reply.reasons) == [
        listing_pb2.MODERATION_REASON_PROHIBITED_ITEM,
        listing_pb2.MODERATION_REASON_SCAM,
    ]
    assert reply.unreadable


async def test_screen_listing_mock_clean_text_is_allow():
    """Scenario: Mock backend allows a listing without the marker."""
    async with _serving() as stub:
        reply = await stub.ScreenListing(
            _screen_req(), metadata=_service_md("ai.classify")
        )

    assert reply.verdict == ai_pb2.SCREEN_VERDICT_ALLOW
    assert list(reply.reasons) == []
    assert reply.backend == "mock"


@pytest.mark.parametrize("title", ["", "   ", "\t\n "])
async def test_screen_listing_blank_title_is_invalid_argument(title):
    """Scenario: Blank title is refused."""
    backend = _RecordingScreen()
    async with _serving(screen=backend) as stub:
        error = await _fails(
            stub.ScreenListing(
                _screen_req(title=title), metadata=_service_md("ai.classify")
            )
        )

    assert error.code() == grpc.StatusCode.INVALID_ARGUMENT
    assert backend.calls == 0


async def test_screen_listing_provider_error_is_unavailable():
    """Scenario: Provider error is UNAVAILABLE, never ALLOW."""
    backend = _RecordingScreen(fail=True)
    async with _serving(screen=backend) as stub:
        error = await _fails(
            stub.ScreenListing(_screen_req(), metadata=_service_md("ai.classify"))
        )

    assert error.code() == grpc.StatusCode.UNAVAILABLE
    assert backend.calls == 1


async def test_screen_listing_requires_the_scope():
    """Scenario: Caller without the scope is refused."""
    backend = _RecordingScreen()
    async with _serving(screen=backend) as stub:
        error = await _fails(
            stub.ScreenListing(_screen_req(), metadata=_service_md("listing.read"))
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert backend.calls == 0


async def test_screen_listing_user_principal_is_refused():
    """Scenario: User principal holding the scope is refused."""
    backend = _RecordingScreen()
    async with _serving(screen=backend) as stub:
        error = await _fails(
            stub.ScreenListing(
                _screen_req(), metadata=_md("u1", "ai.classify", ptype="user")
            )
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert backend.calls == 0


async def test_screen_listing_without_principal_is_unauthenticated():
    """Scenario: Call without a principal is refused."""
    backend = _RecordingScreen()
    async with _serving(screen=backend) as stub:
        error = await _fails(stub.ScreenListing(_screen_req()))

    assert error.code() == grpc.StatusCode.UNAUTHENTICATED
    assert backend.calls == 0


async def test_screen_listing_does_not_log_listing_text():
    """Scenario: Screening does not log listing text."""
    records = []
    sink = logger.add(lambda m: records.append(m.record), level="DEBUG")
    try:
        async with _serving() as stub:
            await stub.ScreenListing(
                _screen_req(
                    title="SECRET-TITLE-123",
                    description="SECRET-DESC-456",
                    listing_id="listing-789",
                ),
                metadata=_service_md("ai.classify"),
            )
    finally:
        logger.remove(sink)

    rendered = [f"{r['message']} {r['extra']}" for r in records]
    assert not any("SECRET-TITLE-123" in r or "SECRET-DESC-456" in r for r in rendered)
    mine = [r for r in rendered if "listing-789" in r]
    assert any("allow" in r.lower() and "mock" in r for r in mine)


class _FakeGrounding:
    """Fake ListingGrounding at the search/domain boundary."""

    def __init__(self, result: GroundedCards) -> None:
        self._result = result
        self.calls = 0

    async def ground(self, query: str) -> GroundedCards:
        self.calls += 1
        return self._result


_HEX32 = re.compile(r"^[0-9a-f]{32}$")


async def test_provenance_on_a_grounded_answer_is_mapped_to_proto():
    """Scenario: Provenance on a grounded answer."""
    card = ProductCard(listing_id="l-1", title="Tai nghe A", price=350000)
    grounding = _FakeGrounding(GroundedCards(cards=[card], search_model_version="sv-9"))
    async with _serving(grounding=grounding) as stub:
        first = await stub.ShoppingAssistant(
            ai_pb2.ShoppingAssistantRequest(message="tai nghe"), metadata=_md("b1")
        )
        second = await stub.ShoppingAssistant(
            ai_pb2.ShoppingAssistantRequest(message="tai nghe"), metadata=_md("b1")
        )

    assert _HEX32.match(first.request_id)
    assert first.request_id != second.request_id
    assert first.model_version == "mock:assistant-v1|sv-9"
    assert [c.listing_id for c in first.product_cards] == ["l-1"]


async def test_provenance_when_search_failed_has_no_search_part():
    """Scenario: Provenance when search failed."""
    grounding = _FakeGrounding(GroundedCards(failed=True))
    async with _serving(grounding=grounding) as stub:
        reply = await stub.ShoppingAssistant(
            ai_pb2.ShoppingAssistantRequest(message="tai nghe"), metadata=_md("b1")
        )

    assert _HEX32.match(reply.request_id)
    assert reply.model_version == "mock:assistant-v1"
    assert list(reply.product_cards) == []


async def test_caller_without_the_shopper_scope_is_denied_before_grounding():
    """Scenario: Caller without the shopper scope is denied."""
    grounding = _FakeGrounding(GroundedCards(search_model_version="sv-9"))
    async with _serving(require_ai_use=True, grounding=grounding) as stub:
        error = await _fails(
            stub.ShoppingAssistant(
                ai_pb2.ShoppingAssistantRequest(message="tai nghe"),
                metadata=_md("b1", "listing.read"),
            )
        )

    assert error.code() == grpc.StatusCode.PERMISSION_DENIED
    assert grounding.calls == 0


async def test_no_demo_cards_when_nothing_is_grounded():
    """Scenario: No demo cards when nothing is grounded."""
    async with _serving() as stub:
        reply = await stub.ShoppingAssistant(
            ai_pb2.ShoppingAssistantRequest(message="tai nghe bluetooth"),
            metadata=_md("b1"),
        )

    assert list(reply.product_cards) == []
