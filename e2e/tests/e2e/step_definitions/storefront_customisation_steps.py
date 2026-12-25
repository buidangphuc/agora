"""Storefront customisation steps (OpenSpec change `domain-storefront-customisation`).

Everything goes through the real gateway: seller tokens and listings created via API.
"""

from __future__ import annotations

import uuid
from typing import Any

from pytest_bdd import given, parsers, when

from src.api.services import ListingService
from src.models import Listing
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support.plan_support import set_seller_plan
from tests.e2e.support.world import World

_LETTERS = "ABCDEF"


def _token(world: World) -> str:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    return seller.token


def _svc(world: World) -> ListingService:
    return ListingService(token=_token(world))


def _seller_id(world: World) -> str:
    return _principal_id(_token(world))


def _slug(world: World) -> str:
    return world.state.extra.setdefault("slug", f"e2e-sf-{uuid.uuid4().hex[:10]}")


def _ids(world: World, letters: str) -> list[str]:
    by_letter = world.state.extra["listing_by_letter"]
    return [by_letter[c.strip()] for c in letters.split(",")]


def _create_listing(token: str, title: str) -> str:
    listing = Listing(
        title=title,
        category_id="cat-electronics",
        price=1_000_000,
        stock=10,
        status="published",
        description="Seed for storefront-customisation e2e.",
    )
    return ListingService(token=token).create_listing(listing)


def _save(world: World, **fields: Any) -> dict[str, Any]:
    body = {"slug": _slug(world), **fields}
    return _svc(world).upsert_full_storefront(body)


@given(parsers.parse("the seller owns {n:d} published listings"))
def seller_owns_listings(world: World, n: int) -> None:
    token = _token(world)
    world.state.extra["listing_by_letter"] = {
        _LETTERS[i]: _create_listing(token, f"[E2E] Storefront {_LETTERS[i]}") for i in range(n)
    }


@given(parsers.parse('the seller features the listings in the order "{order}"'))
@when(parsers.parse('the seller features the listings in the order "{order}"'))
def seller_features(world: World, order: str) -> None:
    set_seller_plan(_token(world))
    _save(world, featuredListingIds=_ids(world, order))
