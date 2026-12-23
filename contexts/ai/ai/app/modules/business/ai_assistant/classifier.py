import re
from typing import Final

from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.text import strip_accents

_COD: Final = re.compile(r"\bcod\b|thanh toan khi nhan|giao hang thu tien")
_RETURNS: Final = re.compile(r"doi tra|tra hang|hoan tien|hoan hang|bao hanh|\breturn")
_STOCK: Final = re.compile(r"con hang|het hang|ton kho|in stock|\bstock\b")
_PRICE: Final = re.compile(r"\bgia\b|bao nhieu|\bprice\b|\bcost\b|bao tien")


def classify_feature(message: str, grounding: GroundedCards) -> str:
    norm = strip_accents(message).replace("đ", "d").lower()
    if _COD.search(norm):
        return "cod"
    if _RETURNS.search(norm):
        return "returns"
    if _STOCK.search(norm):
        return "stock"
    if grounding.cards and not grounding.failed and _PRICE.search(norm):
        return "price"
    return "general"
