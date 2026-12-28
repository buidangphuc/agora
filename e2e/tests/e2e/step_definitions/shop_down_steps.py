"""Steps for ops/shop_down.feature (change shop-rules): shop is stopped and started again."""

from __future__ import annotations

import os
import re
import subprocess
from typing import Any

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.api.services import ShopService
from src.constants import routes, timeouts
from tests.e2e.support import d2_support as d2
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.srm_support import eventually
from tests.e2e.support.world import World


def bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("shop_down", {})


def _compose(*args: str) -> None:
    subprocess.run(
        [os.getenv("DC_WRAPPER", pe.DC_WRAPPER_DEFAULT), *args],
        check=True,
        capture_output=True,
        text=True,
        timeout=180,
    )


@given("a product of a shop and a signed-in buyer with an address")
def product_and_buyer(world: World) -> None:
    b = bag(world)
    b["shop"] = d2.seed_shop()
    d2.seed_buyer(world)


@when("the shop service is stopped")
def stop_shop(world: World) -> None:
    shop = bag(world)["shop"]

    def start() -> None:
        _compose("start", "shop")
        service = ShopService()
        try:
            eventually(
                lambda: service.get_shop(ownerId=shop["seller_id"]), "shop answering again", 120
            )
        finally:
            service.close()

    world.add_cleanup(start)
    _compose("stop", "shop")


@then("the product page shows the fallback name of the shop")
def fallback_name(world: World) -> None:
    listing_id = bag(world)["shop"]["listing_id"]
    path = routes.LISTING_DETAIL.format(listing_id=listing_id)
    world.page.goto(f"{world.settings.base_url.rstrip('/')}{path}", wait_until="domcontentloaded")
    expect(world.page.get_by_text(re.compile("Shop #")).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then("the buyer places an order for the product")
def places_order(world: World) -> None:
    order_id = d2.place_order(world, bag(world)["shop"])
    assert order_id
