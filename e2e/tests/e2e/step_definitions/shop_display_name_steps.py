"""Shop display-name steps (OpenSpec change `shop-display-name`).

Sellers are seeded through the gateway API (UpsertStorefront with a seller token);
the shop id is the seller's principal id (JWT `sub`). The UI assertions read the
shop-profile header; the cart scenario asserts the BatchGetStorefronts lookup the
cart wrapper performs (the cart view has no per-shop group header yet; the
header assertion is added with the ui-phase cart grouping).
"""

from __future__ import annotations

import uuid

from pytest_bdd import given, parsers

from src.api.services import ListingService
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support.world import World


def _seller_svc(world: World, token: str) -> ListingService:
    return ListingService(token=token)


def _slug() -> str:
    return f"e2e-shop-{uuid.uuid4().hex[:10]}"


def _seller_id(world: World) -> str:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    return _principal_id(seller.token)


@given(parsers.parse('the seller sets the shop display name to "{name}"'))
def seller_sets_name(world: World, name: str) -> None:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    slug = world.state.extra.setdefault("slug", _slug())
    _seller_svc(world, seller.token).upsert_storefront(slug, name)
