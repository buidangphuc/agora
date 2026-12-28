"""Shop display-name steps (OpenSpec change `shop-display-name`).

The name is the name of the seller's shop in the shop service; the seller renames it through the
gateway. The UI assertions read the shop-profile header.
"""

from __future__ import annotations

from pytest_bdd import given, parsers

from src.api.services import rename_shop
from tests.e2e.support.world import World


@given(parsers.parse('the seller sets the shop display name to "{name}"'))
def seller_sets_name(world: World, name: str) -> None:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    rename_shop(seller.token, name)
