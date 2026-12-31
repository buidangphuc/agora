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

_REPLIES: Final = {
    CopilotIntent.SHIPPING: (
        "Dạ chào bạn, thời gian giao hàng phụ thuộc vào khu vực nhận. Bạn cho shop xin địa chỉ nhận hàng để shop kiểm tra giúp bạn nhé ạ.",
        "Chào bạn, bạn gửi shop địa chỉ nhận hàng, shop sẽ xác nhận với đơn vị vận chuyển và báo lại bạn ạ.",
        "Dạ bạn có thể theo dõi lộ trình đơn hàng trên ứng dụng sau khi đặt nha. Bạn cho shop xin địa chỉ để shop hỗ trợ thêm ạ!",
    ),
    CopilotIntent.PRICE: (
        "Dạ bạn xem giá hiện tại trên trang sản phẩm giúp shop nhé ạ. Nếu có thay đổi về giá, shop sẽ báo bạn sớm ạ.",
        "Chào bạn, bạn cho shop biết số lượng bạn cần, shop kiểm tra giá giúp bạn rồi phản hồi nhé!",
        "Dạ bạn nhắn shop số lượng cụ thể, shop xem xét hỗ trợ giá rồi báo lại bạn ạ.",
    ),
    CopilotIntent.QUALITY: (
        "Dạ bạn cho shop xin ít thời gian xác nhận thông tin này rồi phản hồi bạn chính xác nhé ạ.",
        "Chào bạn, bạn xem mô tả và hình ảnh trên trang sản phẩm, điều gì bạn muốn hỏi thêm shop sẽ xác nhận giúp bạn ạ.",
        "Dạ bạn nhắn rõ điều bạn quan tâm về sản phẩm, shop sẽ kiểm tra và trả lời bạn sớm nhất ạ.",
    ),
    CopilotIntent.SIZE: (
        "Dạ bạn cho shop xin thêm thông tin chiều cao và cân nặng để shop tư vấn chuẩn size nhất cho bạn nhé!",
        "Chào bạn, mẫu này form chuẩn regular/oversize thoải mái. Nếu bạn thích mặc rộng rãi một chút có thể tăng 1 size nha!",
        "Dạ bạn xem bảng quy đổi kích thước ở phần mô tả sản phẩm, hoặc nhắn tin số đo 3 vòng để shop chọn size vừa vặn nhất cho bạn ạ.",
    ),
    CopilotIntent.GENERAL: (
        "Dạ chào bạn! Shop có thể hỗ trợ thông tin chi tiết gì cho bạn về sản phẩm này ạ?",
        "Dạ cảm ơn bạn đã quan tâm đến sản phẩm của shop. Bạn cần tư vấn thêm về tính năng, màu sắc hay khuyến mãi cứ nhắn shop nhé!",
        "Chào bạn! Bạn nhắn shop điều bạn quan tâm về sản phẩm, shop sẽ phản hồi bạn sớm nhé!",
    ),
}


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
        return [
            "Dạ chào bạn, shop kiểm tra tình trạng sản phẩm rồi phản hồi bạn sớm nhé ạ.",
            "Chào bạn, bạn cho shop xin thêm size hoặc màu bạn quan tâm để shop kiểm tra giúp bạn ạ.",
            "Dạ bạn chờ shop một chút để xác nhận hàng trong kho rồi báo lại bạn nhé!",
        ]
    if facts.stock <= 0:
        return [
            "Dạ chào bạn, sản phẩm này hiện đã hết hàng ạ. Shop xin lỗi vì sự bất tiện này.",
            "Chào bạn, mẫu này tạm hết hàng rồi ạ. Bạn để lại tin nhắn, shop sẽ báo khi có hàng trở lại nhé!",
            "Dạ sản phẩm này đang hết hàng, bạn xem thử các mẫu tương tự của shop nhé ạ.",
        ]
    return [
        "Dạ chào bạn, sản phẩm này bên shop vẫn còn hàng ạ! Bạn đặt sớm để shop xử lý đơn cho bạn nhé.",
        "Chào bạn, shop còn hàng ạ. Bạn cần shop tư vấn thêm về size hay màu sắc không ạ?",
        "Dạ sản phẩm này shop còn hàng bạn nhé! Bạn chốt đơn để shop chuẩn bị hàng cho bạn ạ.",
    ]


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
    return list(_REPLIES[intent])
