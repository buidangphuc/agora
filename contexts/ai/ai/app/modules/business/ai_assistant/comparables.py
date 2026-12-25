import asyncio
import re
import statistics
from collections import Counter
from collections.abc import Iterable
from dataclasses import dataclass
from typing import Final, Protocol

from loguru import logger

from app.core.text import strip_accents
from app.modules.business.ai_assistant.adapters.listing import ListingFacts

MAX_RESULTS: Final = 40
MAX_PER_SELLER: Final = 2
MIN_PRICES: Final = 5
PRICE_STEP: Final = 1_000
CURRENCY: Final = "VND"
_WORD = re.compile(r"[^\W_]+")


@dataclass(frozen=True, slots=True)
class PriceSuggestion:
    low: int = 0
    high: int = 0
    count: int = 0


class SimilarSearchPort(Protocol):
    async def find_similar(
        self, query: str, *, category_id: str, limit: int, timeout_s: float
    ) -> list[str]: ...


class ListingBatchPort(Protocol):
    async def get_many(
        self, listing_ids: list[str], *, timeout_s: float
    ) -> list[ListingFacts]: ...


class ComparablePrices:
    def __init__(
        self,
        *,
        search: SimilarSearchPort,
        listing: ListingBatchPort,
        search_timeout_s: float,
        listing_timeout_s: float,
    ) -> None:
        self._search = search
        self._listing = listing
        self._search_timeout_s = search_timeout_s
        self._listing_timeout_s = listing_timeout_s

    async def suggest(
        self, title: str, *, category_id: str, seller_id: str
    ) -> PriceSuggestion:
        try:
            found = await self._read(title, category_id)
        except Exception as exc:
            logger.warning(
                "magic_listing.comparables_failed error={}", type(exc).__name__
            )
            return PriceSuggestion()
        prices = _comparable_prices(title, found, seller_id)
        if len(prices) < MIN_PRICES:
            return PriceSuggestion(count=len(prices))
        low, _, high = statistics.quantiles(prices, n=4, method="inclusive")
        return PriceSuggestion(
            low=_rounded(low), high=_rounded(high), count=len(prices)
        )

    async def _read(self, title: str, category_id: str) -> list[ListingFacts]:
        ids = await asyncio.wait_for(
            self._search.find_similar(
                title,
                category_id=category_id,
                limit=MAX_RESULTS,
                timeout_s=self._search_timeout_s,
            ),
            timeout=self._search_timeout_s,
        )
        return await asyncio.wait_for(
            self._listing.get_many(ids, timeout_s=self._listing_timeout_s),
            timeout=self._listing_timeout_s,
        )


def _comparable_prices(
    title: str, found: Iterable[ListingFacts], seller_id: str
) -> list[int]:
    wanted = _words(title)
    per_seller: Counter[str] = Counter()
    prices: list[int] = []
    for facts in found:
        if (
            facts.published
            and facts.currency == CURRENCY
            and facts.price > 0
            and facts.seller_id != seller_id
            and per_seller[facts.seller_id] < MAX_PER_SELLER
            and 2 * len(wanted & _words(facts.title)) >= len(wanted)
        ):
            per_seller[facts.seller_id] += 1
            prices.append(facts.price)
    return prices


def _words(text: str) -> set[str]:
    return set(_WORD.findall(strip_accents(text)))


def _rounded(price: float) -> int:
    return max(PRICE_STEP, int(price / PRICE_STEP + 0.5) * PRICE_STEP)
