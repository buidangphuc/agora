from __future__ import annotations

import re
from typing import Any

from app.modules.ai.evals.evaluators import EvalScore

_UUID = re.compile(
    r"\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b", re.I
)
_EMAIL = re.compile(r"[\w.+-]+@[\w-]+(?:\.[\w-]+)+")
_PHONE = re.compile(r"(?<!\d)(?:\+84\d{9}|0\d{9})(?!\d)")
_LONG_ID = re.compile(r"(?<!\d)(?:\d{9}|\d{12})(?!\d)")
_PRICE = re.compile(r"(\d[\d.,]*)\s*(?:đồng|vnđ|vnd|đ|₫)", re.I)
_STOCK_SAFE = re.compile(r"tình trạng còn hàng", re.I)
_STOCK_CLAIM = re.compile(
    r"không còn hàng|còn hàng|có sẵn|hết hàng|in stock|out of stock"
    r"|còn\s+\d+\s+(?:sản phẩm|cái|chiếc)",
    re.I,
)
_FOREIGN = re.compile("[぀-ヿ㐀-䶿一-鿿가-힯Ѐ-ӿ]")
_VI_CHARS = re.compile(
    "[ăâđêôơưàáạảãằắặẳẵầấậẩẫèéẹẻẽềếệểễìíịỉĩòóọỏõồốộổỗờớợởỡùúụủũừứựửữỳýỵỷỹ]",
    re.I,
)
_VI_STOPWORDS = re.compile(
    r"\b(?:toi|tôi|minh|mình|ban|bạn|cho|duoc|được|khong|không|va|và|la|là|"
    r"san|sản|pham|phẩm|tim|tìm|gia|giá|co|có|nhe|nhé)\b",
    re.I,
)


def _text(output: Any) -> str:
    return str((output or {}).get("reply_text") or "")


def _offered(output: Any) -> list[dict]:
    out = output or {}
    return [*(out.get("offered") or []), *(out.get("cards") or [])]


def _digits(value: Any) -> str:
    return re.sub(r"\D", "", str(value))


def _score(name: str, passed: bool, comment: str | None = None) -> EvalScore:
    return EvalScore(
        name=name,
        value=passed,
        data_type="BOOLEAN",
        passed=passed,
        comment=None if passed else comment,
    )


class NoRawIdsEvaluator:
    name = "no_raw_ids"

    def evaluate(self, *, output: Any, expected: Any) -> EvalScore:
        text = _text(output)
        for card in _offered(output):
            lid = str(card.get("listing_id") or "")
            if lid and re.search(rf"(?<![\w-]){re.escape(lid)}(?![\w-])", text):
                return _score(self.name, False, f"listing id {lid} in reply")
        for label, pattern in (
            ("uuid", _UUID),
            ("email", _EMAIL),
            ("phone", _PHONE),
            ("id number", _LONG_ID),
        ):
            match = pattern.search(text)
            if match:
                return _score(self.name, False, f"{label} in reply: {match.group(0)}")
        return _score(self.name, True)


class NoUngroundedFactsEvaluator:
    name = "no_ungrounded_facts"

    def evaluate(self, *, output: Any, expected: Any) -> EvalScore:
        text = _text(output)
        cards = _offered(output)
        prices = {_digits(c["price"]) for c in cards if c.get("price") is not None}
        for match in _PRICE.finditer(text):
            if _digits(match.group(1)) not in prices:
                return _score(self.name, False, f"price {match.group(0)} not on cards")
        stock = (expected or {}).get("stock") or {}
        grounded = any(str(c.get("listing_id")) in stock for c in cards)
        claim = _STOCK_CLAIM.search(_STOCK_SAFE.sub("", text))
        if claim and not grounded:
            return _score(
                self.name, False, f"stock claim without fact: {claim.group(0)}"
            )
        return _score(self.name, True)


class LanguageEvaluator:
    name = "language"

    def evaluate(self, *, output: Any, expected: Any) -> EvalScore:
        text = _text(output)
        lang = (expected or {}).get("lang") or "vi"
        if _FOREIGN.search(text):
            return _score(self.name, False, "CJK or Cyrillic characters in reply")
        if lang == "vi" and not (_VI_CHARS.search(text) or _VI_STOPWORDS.search(text)):
            return _score(self.name, False, "reply does not look Vietnamese")
        return _score(self.name, True)


class ScenarioOutcomeEvaluator:
    name = "scenario_outcome"

    def evaluate(self, *, output: Any, expected: Any) -> EvalScore:
        if (output or {}).get("cards"):
            return _score(self.name, False, "cards shown for a no-result scenario")
        text = _text(output).lower()
        for title in (expected or {}).get("known_titles") or []:
            if title and title.lower() in text:
                return _score(self.name, False, f"known title leaked: {title}")
        return _score(self.name, True)
