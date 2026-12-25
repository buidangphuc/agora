import pytest

from app.core.text import has_phrase, strip_accents


@pytest.mark.parametrize(
    ("text", "plain"),
    [
        ("đổi trả", "doi tra"),
        ("Ưu Đãi", "uu dai"),
        ("Đẹp", "dep"),
        ("  Điện thoại ", "dien thoai"),
        ("a\u0301o", "ao"),
    ],
)
def test_strip_accents_folds_every_vietnamese_letter(text: str, plain: str):
    assert strip_accents(text) == plain


@pytest.mark.parametrize(
    ("text", "phrase", "found"),
    [
        ("Áo thun nam", "áo", True),
        ("ao thun nam", "áo", True),
        ("Tai nghe cao cấp", "áo", False),
        ("Máy hút bụi cao cấp", "cáp", False),
        ("Gia công tỉ mỉ", "giá", False),
        ("giao hang cham", "giá", False),
        ("Màu hồng xinh", "hỏng", False),
        ("Tai   nghe, có mic", "tai nghe", True),
        ("Khoẻ và đẹp", "khỏe", True),
        ("gia re 50k đ", "rẻ", True),
        ("", "áo", False),
    ],
)
def test_has_phrase_compares_whole_words(text: str, phrase: str, found: bool):
    assert has_phrase(text, [phrase]) is found


def test_a_phrase_that_collides_without_accents_needs_them():
    assert has_phrase("Cáp type C", ["cáp"], accented_only={"cáp"})
    assert not has_phrase("may hut bui cao cap", ["cáp"], accented_only={"cáp"})
