import asyncio
import re
import unicodedata
from dataclasses import dataclass, field
from decimal import Decimal, InvalidOperation
from typing import Final, Protocol

from loguru import logger

from app.core.text import strip_accents
from app.modules.business.ai_assistant.adapters.listing import ListingFacts
from app.modules.business.ai_assistant.adapters.search import (
    SearchHitFacts,
    SearchOutcome,
)
from app.modules.business.ai_assistant.schemas import ProductCard

MAX_CARDS: Final = 5

THOUSAND: Final = r"k|nghìn|nghin|ngàn|ngan"
MILLION: Final = r"triệu|trieu|tr"
MIN_BARE_AMOUNT: Final = 1_000
_MILLION_AND_THOUSAND = re.compile(
    rf"(?<![\d.,])(\d+)\s*(?:{MILLION})\s*(\d{{1,3}})\s*(?:{THOUSAND})(?!\w)"
)
_MILLION_AND_HALF = re.compile(
    rf"(?<![\d.,])(\d+)\s*(?:{MILLION})\s*(?:rưỡi|rưởi|ruoi)(?!\w)"
)
_MILLION_AND_BARE_THOUSANDS = re.compile(
    rf"(?<![\d.,])(\d+)\s*(?:{MILLION})\s+([1-9]\d0)"
    r"(?=\s*(?:(?:đ|₫|đồng(?!\s+hồ)|dong|vnđ|vnd)(?!\w)|[.,](?!\d)|[^\w\s.,]|$))"
)
_MILLION_AND_FRACTION = re.compile(r"(?<!\d)(\d+)tr(\d{1,3})(?:đ|₫)?(?!\w)")
_RESOLUTION_AFTER_MILLION = re.compile(rf"(\d\s*(?:{MILLION}))\s+[2458]k(?!\w)")
_GROUPED = re.compile(r"[1-9]\d{0,2}(?:[.,]\d{3})+")
_PRICE_PHRASE = re.compile(
    r"(?:duoi|khong qua|toi da|under|below|max)\s*(\d+(?:[.,]\d+)*)\s*"
    r"(k|nghin|ngan|trieu|tr|m)?\s*(?:d|dong|vnd|₫)?(?![a-z0-9]|[.,]\d)"
)
_UNIT_FACTOR: Final = {
    "k": 1_000,
    "nghin": 1_000,
    "ngan": 1_000,
    "trieu": 1_000_000,
    "tr": 1_000_000,
    "m": 1_000_000,
}


def join_million_amounts(text: str) -> str:
    text = unicodedata.normalize("NFKC", text).lower()
    text = _MILLION_AND_THOUSAND.sub(lambda m: f"{m[1]}.{int(m[2]):03d}tr", text)
    text = _MILLION_AND_HALF.sub(r"\1.5tr", text)
    text = _MILLION_AND_BARE_THOUSANDS.sub(r"\1.\2tr", text)
    return _MILLION_AND_FRACTION.sub(r"\1.\2tr", text)


def amount_in_dong(digits: str, unit: str | None) -> int | None:
    factor = _UNIT_FACTOR[unit] if unit else 1
    if not unit or (factor == 1_000 and _GROUPED.fullmatch(digits)):
        return int(re.sub(r"[.,]", "", digits)) * factor
    try:
        return int(Decimal(digits.replace(",", ".")) * factor)
    except InvalidOperation:
        return None


def parse_max_price(message: str) -> int | None:
    text = unicodedata.normalize("NFKC", message).lower()
    text = join_million_amounts(_RESOLUTION_AFTER_MILLION.sub(r"\1", text))
    norm = strip_accents(text)
    for digits, unit in _PRICE_PHRASE.findall(norm):
        amount = amount_in_dong(digits, unit)
        if amount and (unit or amount >= MIN_BARE_AMOUNT):
            return amount
    return None


class SearchPort(Protocol):
    async def search(
        self,
        query: str,
        *,
        max_price: int | None,
        page_size: int,
        timeout_s: float,
    ) -> SearchOutcome: ...


class ListingPort(Protocol):
    async def get(
        self, listing_id: str, *, timeout_s: float
    ) -> ListingFacts | None: ...


@dataclass(frozen=True, slots=True)
class GroundedCards:
    cards: list[ProductCard] = field(default_factory=list)
    search_model_version: str | None = None
    failed: bool = False


def _rating_text(hit: SearchHitFacts) -> str:
    if hit.review_count <= 0:
        return ""
    return f"{hit.rating_avg:.1f}/5 ({hit.review_count} đánh giá)"


class ListingGrounding:
    def __init__(
        self,
        *,
        search: SearchPort,
        listing: ListingPort,
        search_timeout_s: float,
        listing_timeout_s: float,
    ) -> None:
        self._search = search
        self._listing = listing
        self._search_timeout_s = search_timeout_s
        self._listing_timeout_s = listing_timeout_s

    async def ground(
        self, query: str, *, page_size: int | None = None
    ) -> GroundedCards:
        max_price = parse_max_price(query)
        try:
            outcome = await asyncio.wait_for(
                self._search.search(
                    query,
                    max_price=max_price,
                    page_size=page_size or MAX_CARDS,
                    timeout_s=self._search_timeout_s,
                ),
                timeout=self._search_timeout_s,
            )
        except Exception as exc:
            logger.warning(
                "shopping_assistant.search_failed error={}: {}",
                type(exc).__name__,
                str(exc)[:200],
            )
            return GroundedCards(failed=True)

        hits = outcome.hits[: page_size or MAX_CARDS]
        results = await asyncio.gather(
            *(self._hydrate(hit) for hit in hits), return_exceptions=True
        )
        failures = [r for r in results if isinstance(r, BaseException)]
        for exc in failures:
            logger.warning(
                "shopping_assistant.listing_failed error={}: {}",
                type(exc).__name__,
                str(exc)[:200],
            )
        cards = [
            card
            for card in results
            if isinstance(card, ProductCard)
            and (max_price is None or card.price <= max_price)
        ]
        return GroundedCards(
            cards=cards,
            search_model_version=outcome.model_version or None,
            failed=bool(hits) and len(failures) == len(hits),
        )

    async def _hydrate(self, hit: SearchHitFacts) -> ProductCard | None:
        facts = await asyncio.wait_for(
            self._listing.get(hit.listing_id, timeout_s=self._listing_timeout_s),
            timeout=self._listing_timeout_s,
        )
        if facts is None or not facts.published:
            return None
        return ProductCard(
            listing_id=facts.listing_id,
            title=facts.title,
            price=facts.price,
            currency=facts.currency,
            rating=hit.rating_avg if hit.review_count > 0 else 0.0,
            rating_text=_rating_text(hit),
        )
