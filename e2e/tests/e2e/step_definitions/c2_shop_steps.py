"""Extra shop-display-name steps (area c2): validation, spoofing, batch edge cases, UI lists.

Builds on shop_display_name_steps (seeding a named seller, second seller, cart).
"""

from __future__ import annotations


import httpx
from pytest_bdd import when

from config.settings import get_settings
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _seller_id(world: World) -> str:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    return _principal_id(seller.token)


def _seller_token(world: World) -> str:
    return world.state.seeded_seller.token


def _assert_invalid(resp: httpx.Response) -> None:
    assert resp.status_code == httpx.codes.BAD_REQUEST, f"{resp.status_code}: {resp.text}"
    assert resp.json().get("code") == "invalid_argument", resp.text


# ── Invalid names ────────────────────────────────────────────────────────
# ── Spoofed seller id ────────────────────────────────────────────────────
# ── Batch edge cases ─────────────────────────────────────────────────────
# ── Following list ───────────────────────────────────────────────────────
@when("the buyer opens the following page")
def open_following(world: World) -> None:
    world.page.goto(f"{world.settings.base_url}/account/following", wait_until="domcontentloaded")


# ── Product detail ───────────────────────────────────────────────────────


# ── Lookup failure (destructive) ─────────────────────────────────────────
