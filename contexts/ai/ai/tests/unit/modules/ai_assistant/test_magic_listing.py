import pytest

from app.core.redaction import RedactionPolicy
from app.modules.business.ai_assistant.listing import ListingCopywriter
from app.modules.business.ai_assistant.schemas import MagicListingRequest


def _suggest(title: str, category: str = ""):
    return ListingCopywriter(redaction=RedactionPolicy(mode="redacted")).generate(
        MagicListingRequest(title_hint=title, category_hint=category)
    )


@pytest.mark.parametrize(
    ("title", "category", "price"),
    [
        ("Tai nghe cao cấp", "cat-electronics", 250000),
        ("Điện thoại Samsung Galaxy A15", "cat-electronics", 0),
        ("Nồi cao áp", "cat-home", 0),
        ("Kem chống nắng Anessa", "cat-beauty", 180000),
        ("Máy hút bụi cao cấp", "", 0),
        ("may hut bui cao cap", "", 0),
        ("Sách giáo khoa", "", 0),
        ("Áo thun", "cat-fashion", 120000),
        ("ao thun", "cat-fashion", 120000),
    ],
)
def test_a_title_is_read_by_whole_words(title: str, category: str, price: int):
    reply = _suggest(title)
    assert (reply.suggested_category_id, reply.suggested_price_min) == (category, price)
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
def test_a_chosen_category_is_shown_by_its_name(category: str, name: str, ending: str):
    reply = _suggest("Quà tặng", category)
    assert reply.suggested_category_id == category
    assert reply.generated_title.endswith(ending)
    assert f"- **Ngành hàng:** {name}\n" in reply.generated_description
    assert category not in reply.generated_description


def test_an_unknown_category_is_left_out():
    reply = _suggest("Tai nghe", "cat-general")
    assert reply.suggested_category_id == ""
    assert "Ngành hàng" not in reply.generated_description
    assert "cat-general" not in reply.generated_description


def test_a_price_of_another_category_is_not_suggested():
    reply = _suggest("Áo phủ máy giặt", "cat-appliances")
    assert (reply.suggested_price_min, reply.suggested_price_max) == (0, 0)
