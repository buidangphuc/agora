import pytest

from app.core.redaction import RedactionPolicy
from app.modules.business.ai_assistant.comparables import PriceSuggestion
from app.modules.business.ai_assistant.listing import ListingCopywriter
from app.modules.business.ai_assistant.schemas import MagicListingRequest


class _Comparables:
    def __init__(self, result: PriceSuggestion) -> None:
        self._result = result
        self.calls: list[tuple[str, str, str]] = []

    async def suggest(
        self, title: str, *, category_id: str, seller_id: str
    ) -> PriceSuggestion:
        self.calls.append((title, category_id, seller_id))
        return self._result


async def _suggest(
    title: str, category: str = "", comparables: _Comparables | None = None
):
    return await ListingCopywriter(
        redaction=RedactionPolicy(mode="redacted"), comparables=comparables
    ).generate(
        MagicListingRequest(title_hint=title, category_hint=category), seller_id="me"
    )


@pytest.mark.parametrize(
    ("title", "category"),
    [
        ("Tai nghe cao cấp", "cat-electronics"),
        ("Điện thoại Samsung Galaxy A15", "cat-electronics"),
        ("Nồi cao áp", "cat-home"),
        ("Kem chống nắng Anessa", "cat-beauty"),
        ("Máy hút bụi cao cấp", ""),
        ("may hut bui cao cap", ""),
        ("Sách giáo khoa", ""),
        ("Áo thun", "cat-fashion"),
        ("ao thun", "cat-fashion"),
    ],
)
async def test_a_title_is_read_by_whole_words(title: str, category: str):
    reply = await _suggest(title)
    assert reply.suggested_category_id == category
    assert ("Ngành hàng" in reply.generated_description) is bool(category)


@pytest.mark.parametrize(
    ("category", "name", "ending"),
    [
        ("cat-fashion", "Thời trang & Phụ kiện", "Chuẩn Xu Hướng"),
        ("cat-electronics", "Điện tử & Công nghệ", "Hiện Đại Gọn Nhẹ"),
        ("cat-home", "Nhà cửa & Đời sống", "Chất Liệu Cao Cấp"),
        ("cat-beauty", "Sắc đẹp & Sức khỏe", "Dưỡng Ẩm Chuyên Sâu"),
        ("cat-books", "Sách & Văn phòng phẩm", "Cao Cấp Tiện Lợi Đa Năng"),
    ],
)
async def test_a_chosen_category_is_shown_by_its_name(
    category: str, name: str, ending: str
):
    reply = await _suggest("Quà tặng", category)
    assert reply.suggested_category_id == category
    assert reply.generated_title.endswith(ending)
    assert f"- **Ngành hàng:** {name}\n" in reply.generated_description
    assert category not in reply.generated_description


async def test_an_unknown_category_is_left_out():
    reply = await _suggest("Tai nghe", "cat-general")
    assert reply.suggested_category_id == ""
    assert "Ngành hàng" not in reply.generated_description
    assert "cat-general" not in reply.generated_description


async def test_a_price_of_another_category_is_not_suggested():
    comparables = _Comparables(PriceSuggestion())
    reply = await _suggest("Áo phủ máy giặt", "cat-appliances", comparables)
    assert comparables.calls == [("Áo phủ máy giặt", "cat-appliances", "me")]
    assert (reply.suggested_price_min, reply.suggested_price_max) == (0, 0)


async def test_no_word_of_the_title_has_a_fixed_price():
    for title in ("Tai nghe", "Áo khoác", "Serum", "Bình giữ nhiệt"):
        reply = await _suggest(title)
        assert (reply.suggested_price_min, reply.suggested_price_max) == (0, 0)
        assert reply.comparable_count == 0


async def test_the_reply_carries_the_range_and_its_number_of_listings():
    comparables = _Comparables(PriceSuggestion(low=110_000, high=130_000, count=6))
    reply = await _suggest("Tai nghe", comparables=comparables)
    assert comparables.calls == [("Tai nghe", "cat-electronics", "me")]
    assert (reply.suggested_price_min, reply.suggested_price_max) == (110_000, 130_000)
    assert reply.comparable_count == 6
