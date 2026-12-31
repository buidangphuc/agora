import pytest

from app.core.redaction import RedactionPolicy
from app.modules.business.ai_assistant.copilot import ChatCopilotService
from app.modules.business.ai_assistant.copilot_llm import claims_availability
from app.modules.business.ai_assistant.schemas import ChatCopilotRequest

SHIPPING = "địa chỉ nhận hàng"
STOCK = "kiểm tra tình trạng sản phẩm"
PRICE = "giá hiện tại"
QUALITY = "xác nhận thông tin này"
SIZE = "chiều cao và cân nặng"
GENERAL = "hỗ trợ thông tin chi tiết gì"


async def _first_draft(message: str) -> str:
    service = ChatCopilotService(redaction=RedactionPolicy(mode="redacted"))
    reply = await service.suggest(
        ChatCopilotRequest(buyer_message=message, seller_id="seller-4e8b1d90")
    )
    return reply.quick_replies[0]


@pytest.mark.parametrize(
    ("message", "expected"),
    [
        ("Sản phẩm này có tính năng gì?", GENERAL),
        ("Bên mình có sản phẩm nào khác?", GENERAL),
        ("Cho mình hỏi giá size L", SIZE),
        ("giao hàng bao lâu vậy shop?", SHIPPING),
        ("shop có freeship không", SHIPPING),
        ("còn hàng không?", STOCK),
        ("con hang khong shop", STOCK),
        ("shop lấy giá sỉ không?", PRICE),
        ("có mã giảm không shop", PRICE),
        ("hàng chính hãng không shop, bảo hành sao?", QUALITY),
        ("mình cao 1m70 nặng 65kg mặc vừa không", SIZE),
        ("shop ơi", GENERAL),
    ],
)
async def test_reply_follows_whole_phrases(message: str, expected: str):
    assert expected in await _first_draft(message)


@pytest.mark.parametrize(
    ("draft", "claims"),
    [
        ("Bên mình có sản phẩm nào khác nữa ạ", False),
        ("Sản phẩm này không còn hàng ạ", False),
        ("Dạ shop còn hàng ạ!", True),
        ("Sản phẩm có sẵn nhé", True),
        ("Da shop co san nhe", True),
        ("Dạ shop còn mẫu này ạ", True),
    ],
)
def test_availability_claim_needs_whole_phrase(draft: str, claims: bool):
    assert claims_availability(draft) is claims
