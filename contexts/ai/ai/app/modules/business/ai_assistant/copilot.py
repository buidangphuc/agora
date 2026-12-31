import asyncio
from enum import StrEnum
from typing import Final

from loguru import logger

from app.core.redaction import RedactionPolicy
from app.core.text import clauses, has_typed_phrase, without_typed_phrases
from app.modules.business.ai_assistant.adapters.listing import ListingFacts
from app.modules.business.ai_assistant.copilot_llm import (
    COPILOT_PROMPT_VERSION,
    LLMCopilotDrafter,
)
from app.modules.business.ai_assistant.grounding import ListingPort
from app.modules.business.ai_assistant.schemas import (
    ChatCopilotRequest,
    ChatCopilotResponse,
)
from app.modules.business.ai_assistant.texts.catalog import replies
from app.modules.business.ai_assistant.texts.keys import ReplyKey

MAX_MESSAGE_CHARS: Final = 1000
MAX_DRAFTS: Final = 3
MAX_DRAFT_CHARS: Final = 300


class CopilotIntent(StrEnum):
    SHIPPING = "shipping"
    STOCK = "stock"
    PRICE = "price"
    QUALITY = "quality"
    SIZE = "size"
    GENERAL = "general"


_PHRASES: Final = (
    (
        CopilotIntent.SHIPPING,
        (
            "bao lâu",
            "mấy ngày",
            "ship",
            "shipping",
            "shipper",
            "freeship",
            "shipcod",
            "giao hàng",
            "khi nào nhận",
            "hỏa tốc",
        ),
    ),
    (
        CopilotIntent.STOCK,
        ("còn hàng", "còn không", "có sẵn", "còn size", "còn màu", "hết hàng"),
    ),
    (
        CopilotIntent.PRICE,
        (
            "giảm giá",
            "voucher",
            "vouchers",
            "bóp giá",
            "giá sỉ",
            "rẻ hơn",
            "mã giảm",
            "ưu đãi",
        ),
    ),
    (
        CopilotIntent.QUALITY,
        (
            "chính hãng",
            "auth",
            "authentic",
            "authen",
            "chất lượng",
            "bảo hành",
            "đổi trả",
            "thật không",
        ),
    ),
    (
        CopilotIntent.SIZE,
        (
            "size",
            "sizes",
            "freesize",
            "oversize",
            "kích thước",
            "cao",
            "nặng",
            "mặc vừa",
            "vừa không",
            "tư vấn",
        ),
    ),
)


class ChatCopilotService:
    def __init__(
        self,
        *,
        redaction: RedactionPolicy,
        listing: ListingPort | None = None,
        listing_timeout_s: float = 0.2,
        drafter: LLMCopilotDrafter | None = None,
    ) -> None:
        self._drafter = drafter
        self._redaction = redaction
        self._listing = listing
        self._listing_timeout_s = listing_timeout_s

    async def suggest(self, request: ChatCopilotRequest) -> ChatCopilotResponse:
        buyer_msg = request.buyer_message.strip()[:MAX_MESSAGE_CHARS]
        logger.info(
            "chat_copilot.replies buyer_message={}",
            self._redaction.redact_text(buyer_msg),
        )
        facts = await self._facts(request)
        model_version = "rules-v1"
        drafts = None
        if self._drafter is not None:
            drafts = await self._drafter.draft(
                self._redaction.redact_text(buyer_msg), facts
            )
            if drafts is not None:
                model_version = f"llm_router:{COPILOT_PROMPT_VERSION}"
        if drafts is None:
            drafts = _generate_smart_replies(buyer_msg, facts)
        return ChatCopilotResponse(
            quick_replies=[d[:MAX_DRAFT_CHARS] for d in drafts[:MAX_DRAFTS]],
            model_version=model_version,
        )

    async def _facts(self, request: ChatCopilotRequest) -> ListingFacts | None:
        if self._listing is None or not request.listing_id:
            return None
        try:
            facts = await asyncio.wait_for(
                self._listing.get(
                    request.listing_id, timeout_s=self._listing_timeout_s
                ),
                timeout=self._listing_timeout_s,
            )
        except Exception as exc:
            logger.warning("chat_copilot.listing_failed error={}", type(exc).__name__)
            return None
        if facts is None or not facts.published or facts.seller_id != request.seller_id:
            return None
        return facts


def _stock_replies(facts: ListingFacts | None) -> list[str]:
    if facts is None:
        return replies(ReplyKey.COPILOT_STOCK_UNKNOWN)
    if facts.stock <= 0:
        return replies(ReplyKey.COPILOT_STOCK_SOLD_OUT)
    return replies(ReplyKey.COPILOT_STOCK_AVAILABLE)


def copilot_intent(buyer_message: str) -> CopilotIntent:
    parts = [
        without_typed_phrases(clause, ("tính năng",))
        for clause in clauses(buyer_message)
    ]
    for intent, phrases in _PHRASES:
        if any(has_typed_phrase(part, phrases) for part in parts):
            return intent
    return CopilotIntent.GENERAL


def _generate_smart_replies(
    buyer_message: str, facts: ListingFacts | None
) -> list[str]:
    intent = copilot_intent(buyer_message)
    if intent is CopilotIntent.STOCK:
        return _stock_replies(facts)
    return replies(ReplyKey[f"COPILOT_{intent.name}"])
