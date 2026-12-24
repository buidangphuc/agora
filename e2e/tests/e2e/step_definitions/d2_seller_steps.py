"""Steps for the seller cockpit (OpenSpec change ui-phase-seller), features
frontend/ui_seller_*.feature. Sellers, listings, buyers and orders are seeded through the
gateway; the browser is logged in as the seller."""

from __future__ import annotations

import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import (
    SellerListingsPage,
    SellerNewListingPage,
    SellerOrderDetailPage,
)
from tests.e2e.support import d2_support as d2
from tests.e2e.support.apps import app_url
from tests.e2e.support.world import World

DESKTOP = {"width": 1280, "height": 800}
PHONE = {"width": 375, "height": 812}


def base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def go(world: World, path: str, viewport: dict | None = None) -> None:
    world.page.set_viewport_size(viewport or DESKTOP)
    work(world).goto(app_url(world.settings, path))


def work(world: World) -> SellerListingsPage:
    return SellerListingsPage(world.page)


def sdetail(world: World) -> SellerOrderDetailPage:
    return SellerOrderDetailPage(world.page)


def studio(world: World) -> SellerNewListingPage:
    return SellerNewListingPage(world.page)


def seller(world: World) -> dict:
    return world.state.extra["d2_seller"]


# ── Seeding ──────────────────────────────────────────────────────────────


@given(parsers.parse("a d2 seller has {count:d} published listings"))
def seller_with_listings(world: World, count: int) -> None:
    d2.seed_seller_session(world, listings=count)


# ── Workplace ────────────────────────────────────────────────────────────


# ── Table list: pagination, links ────────────────────────────────────────


# ── Delete Modal ─────────────────────────────────────────────────────────
@when("the d2 seller confirms the deletion")
def confirm_delete(world: World) -> None:
    work(world).confirm_delete.click()


# ── Listing studio ───────────────────────────────────────────────────────


# ── Seller orders ────────────────────────────────────────────────────────


@when("the d2 seller confirms the handover")
def handover(world: World) -> None:
    page = sdetail(world)
    page.wait_until_interactive(page.ship_button)
    page.ship_button.click()
    expect(page.confirm_dialog).to_be_visible(timeout=timeouts.DEFAULT)
    page.confirm_ship.click()


# ── Wallet, plans, bundles ───────────────────────────────────────────────


# ── Layout shift, images, tracking ───────────────────────────────────────
@when("the d2 seller opens the workplace from the wallet page while the data is slow")
def workplace_slow_soft(world: World) -> None:
    from tests.e2e.step_definitions.d2_quality_steps import install_cls

    page = world.page
    install_cls(world)
    go(world, "/seller/wallet")
    page.wait_for_load_state("networkidle")

    def slow(route) -> None:  # noqa: ANN001
        time.sleep(1.5)
        route.continue_()

    page.route(re.compile(r".*/seller\?_rsc=.*"), slow)
    page.evaluate("window.__cls = 0")
    page.get_by_role("navigation", name="Kênh người bán").locator('a[href="/seller"]').first.click()


@then(
    "a skeleton with the KPI row and table rows shows first and the page then replaces it without a layout shift"
)
def seller_skeleton(world: World) -> None:
    from tests.e2e.step_definitions.d2_quality_steps import cls

    page = world.page
    expect(page.get_by_test_id("seller-skeleton")).to_be_visible(timeout=timeouts.DEFAULT)
    expect(work(world).kpi_row).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_for_timeout(1000)
    soft = cls(page)
    goto_streamed(page, app_url(world.settings, "/seller"), "load")
    expect(work(world).kpi_row).to_be_visible(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(1500)
    hard = cls(page)
    assert soft == 0 and hard == 0, f"cumulative layout shift: soft {soft}, hard {hard}"
