import re
from typing import Protocol

from loguru import logger

from app.core.redaction import RedactionPolicy
from app.core.text import has_phrase
from app.modules.business.ai_assistant.comparables import PriceSuggestion
from app.modules.business.ai_assistant.schemas import (
    MagicListingRequest,
    MagicListingResponse,
)

CATEGORIES = {
    "cat-electronics": "Điện tử & Công nghệ",
    "cat-fashion": "Thời trang & Phụ kiện",
    "cat-home": "Nhà cửa & Đời sống",
    "cat-beauty": "Sắc đẹp & Sức khỏe",
    "cat-sports": "Thể thao & Du lịch",
    "cat-books": "Sách & Văn phòng phẩm",
    "cat-food": "Bách hóa & Thực phẩm",
    "cat-appliances": "Thiết bị gia dụng",
}
KEYWORDS = {
    "cat-fashion": (
        "áo",
        "quần",
        "váy",
        "đầm",
        "giày",
        "dép",
        "túi",
        "balo",
        "mũ",
        "nón",
    ),
    "cat-electronics": (
        "tai nghe",
        "chuột",
        "bàn phím",
        "sạc",
        "cáp",
        "pin",
        "loa",
        "máy tính",
        "điện thoại",
    ),
    "cat-home": (
        "bình",
        "nồi",
        "chảo",
        "đèn",
        "hộp",
        "chăn",
        "ga",
        "gối",
        "kệ",
        "ghế",
        "bàn",
    ),
    "cat-beauty": ("kem", "serum", "son", "phấn", "sữa rửa mặt", "nước hoa", "tắm"),
    "cat-sports": ("vợt", "bóng", "thảm", "xe đạp", "tạ", "chạy bộ"),
}
_ACCENTED_ONLY = frozenset({"cáp", "bàn", "tạ"})
_TITLES = {
    "cat-fashion": "[{}] Form Rộng Unisex Thoáng Mát Chuẩn Xu Hướng",
    "cat-electronics": "{} Thiết Kế Hiện Đại Gọn Nhẹ",
    "cat-home": "{} Đa Năng Tiện Lợi Chất Liệu Cao Cấp",
    "cat-beauty": "{} Dưỡng Ẩm Chuyên Sâu",
}


class ComparablesPort(Protocol):
    async def suggest(
        self, title: str, *, category_id: str, seller_id: str
    ) -> PriceSuggestion: ...


class ListingCopywriter:
    def __init__(
        self,
        *,
        redaction: RedactionPolicy,
        comparables: ComparablesPort | None = None,
    ) -> None:
        self._redaction = redaction
        self._comparables = comparables

    async def generate(
        self, request: MagicListingRequest, *, seller_id: str
    ) -> MagicListingResponse:
        title_hint = request.title_hint.strip()
        logger.info(
            "magic_listing.generate hint={}", self._redaction.redact_text(title_hint)
        )

        category_id = _category(title_hint, request.category_hint)
        generated_title = _generate_seo_title(title_hint, category_id)
        generated_desc = _generate_seo_description(
            title_hint, category_id, generated_title
        )
        price = PriceSuggestion()
        if self._comparables:
            price = await self._comparables.suggest(
                title_hint, category_id=category_id, seller_id=seller_id
            )
        highlight_tags = _generate_tags(title_hint)

        return MagicListingResponse(
            generated_title=generated_title,
            generated_description=generated_desc,
            suggested_category_id=category_id,
            suggested_price_min=price.low,
            suggested_price_max=price.high,
            comparable_count=price.count,
            highlight_tags=highlight_tags,
        )


def _category(title_hint: str, chosen: str) -> str:
    if chosen:
        return chosen if chosen in CATEGORIES else ""
    for category_id, keywords in KEYWORDS.items():
        if has_phrase(title_hint, keywords, accented_only=_ACCENTED_ONLY):
            return category_id
    return ""


def _generate_seo_title(title_hint: str, category_id: str) -> str:
    clean = " ".join(w.capitalize() for w in title_hint.split())
    return _TITLES.get(category_id, "{} Cao Cấp Tiện Lợi Đa Năng").format(clean)


def _generate_seo_description(
    title_hint: str, category_id: str, generated_title: str
) -> str:
    name = CATEGORIES.get(category_id)
    category_line = f"- **Ngành hàng:** {name}\n" if name else ""
    return f"""### 🌟 **{generated_title}**

Chào mừng bạn đến với gian hàng! Sản phẩm **{title_hint}** được thiết kế hiện đại, chất lượng vượt trội nhằm mang lại trải nghiệm tốt nhất cho người dùng.

---

#### 📌 **ĐẶC ĐIỂM NỔI BẬT**
- ✅ **Chất lượng cao cấp:** Gia công tỉ mỉ, chú trọng từng chi tiết.
- ✅ **Thiết kế thông minh:** Tối ưu hóa tính thẩm mỹ và công năng sử dụng hàng ngày.
- ✅ **Độ bền vượt trội:** Sử dụng vật liệu an toàn, thân thiện và bền đẹp theo thời gian.
- ✅ **Dễ dàng sử dụng & vệ sinh:** Phù hợp với mọi đối tượng và nhu cầu sử dụng.

---

#### 📐 **THÔNG SỐ KỸ THUẬT & PHÂN LOẠI**
{category_line}- **Tình trạng:** Người bán bổ sung
- **Xuất xứ:** Người bán bổ sung
- **Màu sắc & Kích thước:** Đa dạng tuỳ chọn theo phân loại sản phẩm.

---

#### 💡 **HƯỚNG DẪN SỬ DỤNG & BẢO QUẢN**
1. Đọc kỹ hướng dẫn sử dụng đi kèm sản phẩm trước khi dùng.
2. Bảo quản nơi khô ráo, thoáng mát, tránh ánh nắng trực tiếp hoặc nhiệt độ quá cao.
3. Vệ sinh định kỳ bằng khăn mềm ẩm để giữ sản phẩm luôn như mới.

---

#### 🛒 **THÔNG TIN BÁN HÀNG**
- Người bán bổ sung điều kiện giao hàng và chính sách áp dụng cho sản phẩm tại mục này.
"""


def _generate_tags(title_hint: str) -> list[str]:
    words = [w.lower() for w in re.findall(r"\w+", title_hint) if len(w) > 1]
    base_tags = ["cao cấp", "tiện lợi", "thiết kế hiện đại"]
    return list(dict.fromkeys(words + base_tags))[:8]
