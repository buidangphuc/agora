"""Review & rating step definitions: existing breakdown filter + richer reviews (F4).

Richer reviews (media, helpful votes, verified-purchase, shop rating rollup) are
seeded through the gateway by the same principal the browser is logged in as, then
asserted in the real listing UI — mirroring the promo e2e seed-via-API/verify-via-UI
pattern.
"""

from __future__ import annotations

import re

from config.settings import get_settings
from src.api.services import BaseService
from src.models import Listing, User
from src.utils import data as fake
from tests.e2e.flows import seed_listing
from tests.e2e.support.world import World

SETTINGS = get_settings()


# ── existing coverage (kept) ─────────────────────────────────────────────
# ── Gateway helpers ──────────────────────────────────────────────────────
def _api(world: World, token: str | None) -> BaseService:
    svc = BaseService(token=token)
    world.state.extra.setdefault("_review_clients", []).append(svc)
    return svc


def _helpful_count(text: str) -> int:
    """Parse the helpful button label '👍 Hữu ích (3)' -> 3."""
    m = re.search(r"\((\d+)\)", text or "")
    return int(m.group(1)) if m else -1


def _seed_seller_and_listing(world: World, prefix: str) -> tuple[User, Listing]:
    sf = world.service_factory
    seller_name = fake.unique_username(f"{prefix}_seller")
    seller_token = sf.auth.register(seller_name, SETTINGS.seed_password, "seller")
    seller = User(
        username=seller_name, password=SETTINGS.seed_password, role="seller", token=seller_token
    )
    listing = Listing(
        title=f"[E2E][Review] {fake.price_vnd():d}",
        category_id="cat-electronics",
        price=2_000_000,
        stock=50,
        status="published",
        description="Sản phẩm seed tự động cho Richer Reviews E2E.",
    )
    seed_listing(world, listing, seller)
    return seller, listing


def _register_buyer(world: World, prefix: str) -> User:
    sf = world.service_factory
    name = fake.unique_username(f"{prefix}_buyer")
    token = sf.auth.register(name, SETTINGS.seed_password, "buyer")
    return User(username=name, password=SETTINGS.seed_password, role="buyer", token=token)


# ── Post a review with a photo ───────────────────────────────────────────
# ── Helpful vote (increments once per user) ──────────────────────────────
# ── Verified-purchase badge for a delivered order ────────────────────────
# ── Shop rating summary ──────────────────────────────────────────────────
