"""Flash-sale campaign ownership (cross-seller regression).

Drives FlashSaleService/CreateCampaign through the gateway Connect API and asserts
the HTTP status team-promotion's ownership check produced (200 owner, 403 another
seller, 400 unknown listing). Self-contained: sellers and the listing are seeded
through the gateway.
"""

from __future__ import annotations

from config.settings import get_settings
from src.utils import data as fake
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _register_seller(world: World, prefix: str) -> str:
    token = world.service_factory.auth.register(
        fake.unique_username(prefix), SETTINGS.seed_password, "seller"
    )
    world.service_factory.set_token(token)
    return token
