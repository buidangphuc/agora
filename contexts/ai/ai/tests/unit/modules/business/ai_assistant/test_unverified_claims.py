import json

import pytest

from app.core.redaction import RedactionPolicy
from app.core.text import strip_accents
from app.modules.business.ai_assistant.claims import has_unverified_claim
from app.modules.business.ai_assistant.copilot import ChatCopilotService
from app.modules.business.ai_assistant.listing import ListingCopywriter
from app.modules.business.ai_assistant.schemas import (
    ChatCopilotRequest,
    MagicListingRequest,
)
from tests.unit.modules.business.ai_assistant.test_copilot_backend import (
    LLM_DRAFTS,
    FakeLLM,
    _llm_service,
    _suggest,
)
from tests.unit.modules.business.ai_assistant.test_copilot_grounding import (
    LISTING,
    SELLER,
    FakeListing,
    _facts,
)

FORBIDDEN = (
    "chinh hang",
    "bao hanh",
    "doi tra",
    "freeship",
    "mien phi van chuyen",
    "24/7",
    "kiem tra hang",
    "dong kiem",
    "voucher",
    "gia tot nhat",
    "uu dai tot nhat",
)
HINTS = [
    "áo thun nam",
    "tai nghe bluetooth",
    "bình giữ nhiệt",
    "serum dưỡng da",
    "vợt cầu lông",
    "sản phẩm lạ",
]
QUESTIONS = [
    "hàng chính hãng không shop, bảo hành sao?",
    "có voucher giảm giá không?",
    "giao hàng bao lâu?",
    "còn hàng không?",
    "mặc size nào vừa?",
    "shop ơi",
]


def _redaction() -> RedactionPolicy:
    return RedactionPolicy(mode="redacted")


@pytest.mark.parametrize("hint", HINTS)
async def test_magic_listing_has_no_unverified_claim(hint):
    result = await ListingCopywriter(redaction=_redaction()).generate(
        MagicListingRequest(title_hint=hint), seller_id=SELLER
    )

    text = strip_accents(
        "\n".join(
            [
                result.generated_title,
                result.generated_description,
                *result.highlight_tags,
            ]
        )
    )
    assert not [word for word in FORBIDDEN if word in text]
    assert not has_unverified_claim(text)


@pytest.mark.parametrize("question", QUESTIONS)
async def test_copilot_template_has_no_unverified_claim(question):
    service = ChatCopilotService(
        redaction=_redaction(), listing=FakeListing(_facts(stock=4))
    )

    response = await service.suggest(
        ChatCopilotRequest(buyer_message=question, seller_id=SELLER, listing_id=LISTING)
    )

    assert len(response.quick_replies) == 3
    for draft in response.quick_replies:
        assert not has_unverified_claim(draft)
        assert not [word for word in FORBIDDEN if word in strip_accents(draft)]


@pytest.mark.parametrize(
    "text",
    [
        "Shop bảo hành 12 tháng chính hãng",
        "Hàng chính hãng 100%",
        "Được đổi trả trong 7 ngày",
        "Có hoàn tiền nếu lỗi",
        "SẢN PHẨM CHÍNH HÃNG",
    ],
)
def test_claim_check_detects_warranty_authenticity_returns(text):
    assert has_unverified_claim(text)


def test_claim_check_passes_plain_text():
    assert not has_unverified_claim("Dạ sản phẩm còn hàng, bạn cần size nào ạ?")


async def test_llm_draft_with_warranty_claim_falls_back(monkeypatch):
    drafts = [
        "Shop bảo hành 12 tháng chính hãng",
        LLM_DRAFTS[1],
        LLM_DRAFTS[2],
    ]
    llm = FakeLLM(json.dumps(drafts))
    service = _llm_service(monkeypatch, llm, FakeListing(_facts(stock=12)))

    response = await _suggest(service)

    assert llm.inputs
    assert response.quick_replies != drafts
    assert response.model_version == "rules-v1"
    assert not any(has_unverified_claim(d) for d in response.quick_replies)


async def test_grounded_llm_drafts_are_kept(monkeypatch):
    llm = FakeLLM(json.dumps(LLM_DRAFTS))
    service = _llm_service(monkeypatch, llm, FakeListing(_facts(stock=12)))

    response = await _suggest(service)

    assert response.quick_replies == LLM_DRAFTS
    assert response.model_version.startswith("llm_router:")
