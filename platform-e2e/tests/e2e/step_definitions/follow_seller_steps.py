"""Follow-seller steps: buyer follows/unfollows a shop and sees it under following.

The shop id is the seeded seller's principal id (the JWT `sub`), decoded from the
token captured by the `@needsSeller` seed. Reuses the login Given from `common_steps`.
"""

from __future__ import annotations

import base64
import json

from pytest_bdd import when

from src.pages.shop_follow_page import ShopFollowPage
from tests.e2e.support.world import World


def _principal_id(token: str) -> str:
    """Decode the `sub` claim (principal id) from a gateway JWT."""
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload)).get("sub", "")


def _shop(world: World) -> ShopFollowPage:
    page = ShopFollowPage(world.page)
    world.set_current_page(page)
    return page


@when("the buyer opens the seeded seller's shop page")
def buyer_opens_seller_shop(world: World) -> None:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    shop_id = _principal_id(seller.token)
    assert shop_id, "Could not derive seller principal id from token"
    world.state.extra["shop_id"] = shop_id
    _shop(world).open(shop_id)
