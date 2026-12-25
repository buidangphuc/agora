import asyncio
from dataclasses import replace
from typing import Any

import pytest

from app.modules.business.ai_assistant.adapters.errors import RetrievalError
from app.modules.business.ai_assistant.adapters.listing import ListingFacts
from app.modules.business.ai_assistant.comparables import (
    ComparablePrices,
    PriceSuggestion,
)
from app.modules.business.ai_assistant.factory import build_ai_assistant_services
from app.modules.business.ai_assistant.schemas import MagicListingRequest

TITLE = "tai nghe bluetooth"
NO_PRICE = PriceSuggestion()


def _facts(price: int, seller: str, **changes: Any) -> ListingFacts:
    values: dict[str, Any] = {
        "listing_id": f"{seller}-{price}",
        "title": "Tai nghe Bluetooth 5.3",
        "price": price,
        "currency": "VND",
        "published": True,
        "seller_id": seller,
    }
    return ListingFacts(**(values | changes))


def _each_its_seller(*prices: int) -> list[ListingFacts]:
    return [_facts(price, f"s{i}") for i, price in enumerate(prices)]


class _Catalogue:
    """Both ports over one list of listings; optionally fails or hangs."""

    def __init__(
        self,
        listings: list[ListingFacts],
        *,
        search: Exception | str = "",
        listing: Exception | str = "",
    ) -> None:
        self._listings = listings
        self._faults = {"search": search, "listing": listing}
        self.searches: list[tuple[str, str, int]] = []

    async def _fault(self, port: str) -> None:
        fault = self._faults[port]
        if isinstance(fault, Exception):
            raise fault
        if fault == "slow":
            await asyncio.sleep(30)

    async def find_similar(
        self, query: str, *, category_id: str, limit: int, timeout_s: float
    ) -> list[str]:
        self.searches.append((query, category_id, limit))
        await self._fault("search")
        return [facts.listing_id for facts in self._listings]

    async def get_many(
        self, listing_ids: list[str], *, timeout_s: float
    ) -> list[ListingFacts]:
        await self._fault("listing")
        return [f for f in self._listings if f.listing_id in listing_ids]


def _prices(catalogue: _Catalogue) -> ComparablePrices:
    return ComparablePrices(
        search=catalogue,
        listing=catalogue,
        search_timeout_s=0.05,
        listing_timeout_s=0.05,
    )


async def _suggest(
    listings: list[ListingFacts], *, title: str = TITLE, seller_id: str = "me"
) -> PriceSuggestion:
    return await _prices(_Catalogue(listings)).suggest(
        title, category_id="", seller_id=seller_id
    )


async def test_the_range_is_the_middle_half_rounded_to_a_thousand():
    result = await _suggest(
        _each_its_seller(100_400, 110_000, 121_500, 130_000, 140_000)
    )

    assert result == PriceSuggestion(low=110_000, high=130_000, count=5)
    assert await _suggest(
        _each_its_seller(100_000, 110_000, 120_000, 130_000, 140_000, 150_000)
    ) == PriceSuggestion(low=113_000, high=138_000, count=6)


async def test_a_price_needs_five_comparable_listings():
    four = _each_its_seller(100_000, 110_000, 120_000, 130_000)

    assert await _suggest(four) == PriceSuggestion(count=4)
    assert (await _suggest([*four, _facts(140_000, "s9")])).low == 110_000


async def test_one_extreme_price_does_not_move_the_range():
    result = await _suggest(
        _each_its_seller(100_000, 110_000, 120_000, 130_000, 120_000_000)
    )

    assert (result.low, result.high) == (110_000, 130_000)


async def test_one_seller_cannot_set_the_price():
    flood = [_facts(500_000 + i, "flood") for i in range(20)]

    assert await _suggest(flood) == PriceSuggestion(count=2)
    mixed = await _suggest([*flood, *_each_its_seller(100_000, 110_000, 120_000)])
    assert mixed.count == 5


async def test_the_listings_of_the_caller_do_not_count():
    own = _each_its_seller(100_000, 110_000, 120_000, 130_000)
    mine = [_facts(140_000, "me"), _facts(150_000, "me")]

    assert await _suggest([*own, *mine]) == PriceSuggestion(count=4)
    assert await _suggest(mine) == NO_PRICE


async def test_a_listing_that_shares_one_word_does_not_count():
    vacuums = [
        _facts(900_000 + i, f"s{i}", title="Máy hút bụi cầm tay") for i in range(6)
    ]

    assert await _suggest(vacuums, title="Máy ảnh Canon") == NO_PRICE
    assert (await _suggest(vacuums, title="may hut bui")).count == 6


@pytest.mark.parametrize(
    "changes", [{"published": False}, {"currency": "USD"}, {"price": 0}]
)
async def test_only_published_prices_in_dong_count(changes: dict[str, Any]):
    odd = replace(_facts(150_000, "s9"), **changes)

    result = await _suggest(
        [*_each_its_seller(100_000, 110_000, 120_000, 130_000), odd]
    )

    assert result == PriceSuggestion(count=4)


async def test_a_tiny_price_is_never_rounded_to_none():
    result = await _suggest(_each_its_seller(100, 200, 300, 400, 499))

    assert (result.low, result.high) == (1_000, 1_000)


async def test_the_search_is_limited_to_the_category_and_forty_results():
    catalogue = _Catalogue([])

    await _prices(catalogue).suggest(TITLE, category_id="cat-home", seller_id="me")

    assert catalogue.searches == [(TITLE, "cat-home", 40)]


@pytest.mark.parametrize("port", ["search", "listing"])
@pytest.mark.parametrize("fault", [RetrievalError("down"), TimeoutError(), "slow"])
async def test_an_outage_gives_a_draft_without_a_price(
    port: str, fault: Exception | str
):
    catalogue = _Catalogue(
        _each_its_seller(100_000, 110_000, 120_000, 130_000, 140_000),
        **{port: fault},  # type: ignore[arg-type]
    )
    services = build_ai_assistant_services(comparables=_prices(catalogue))

    async with asyncio.timeout(2):
        reply = await services.listing.generate(
            MagicListingRequest(title_hint=TITLE), seller_id="me"
        )

    assert reply.generated_title and reply.generated_description
    assert (reply.suggested_price_min, reply.suggested_price_max) == (0, 0)
    assert reply.comparable_count == 0
