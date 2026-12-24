"""Steps of seller/seller_server_paging.feature (change seller-server-paging-ui, initiative seller-centre).

Black box in the browser on the seller app. Orders and listings are seeded through the gateway with
real checkouts, payments, status updates and CreateListing calls; outages stop the real service
container through the docker CLI and the container is started again in teardown.
"""

from __future__ import annotations

import os
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from typing import Any

import httpx
import pytest
from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import timeouts
from src.core.base_page import wait_streamed
from src.models import User
from src.pages import SellerPagingPage
from tests.e2e.flows import login_via_api
from tests.e2e.flows.stack_flow import stop_container
from tests.e2e.support import oic_order_support as s
from tests.e2e.support.world import World

DESKTOP = {"width": 1280, "height": 720}
SEED_WORKERS = 8
LOG_WAIT_S = 15.0
BASES = ["Áo thun", "Phụ kiện", "Giày", "Túi", "Mũ"]


@pytest.fixture
def ssp() -> s.OicWorld:
    w = s.OicWorld()
    w.data["ssp"] = {
        "orders": [],
        "listings": [],
        "tag": uuid.uuid4().hex[:6],
        "page1": [],
        "since": 0.0,
        "durations": [],
        "chosen": [],
    }
    return w


def _d(w: s.OicWorld) -> dict[str, Any]:
    return w.data["ssp"]


def _page(world: World) -> SellerPagingPage:
    return SellerPagingPage(world.page)


def _seller(w: s.OicWorld) -> s.Actor:
    if "seller" not in w.actors:
        s.register(w, "seller", "seller")
    return w.actors["seller"]


def _login(world: World, w: s.OicWorld) -> None:
    actor = _seller(w)
    user = User(username=actor.username, password=get_settings().seed_password, role="seller")
    world.page.set_viewport_size(DESKTOP)
    login_via_api(world, user)


def _listing_body(title: str, status: str, stock: int = 5) -> dict[str, Any]:
    return {
        "listing": {
            "title": title,
            "categoryId": "cat-electronics",
            "price": 100_000,
            "stock": stock,
            "status": status,
            "currency": "VND",
            "description": "seller server paging e2e",
        }
    }


def _create_listing(w: s.OicWorld, title: str, status: str = "LISTING_STATUS_PUBLISHED") -> str:
    resp = s.post(w, _seller(w), s.LISTING, "CreateListing", _listing_body(title, status))
    listing = s.ok(resp).get("listing") or {}
    assert listing.get("id"), resp.text
    return listing["id"]


def _buyer(w: s.OicWorld, idx: int) -> s.Actor:
    key = f"buyer-{idx}"
    if key not in w.actors:
        buyer = s.register(w, key, "buyer")
        s.ensure_address(w, buyer)
    return w.actors[key]


def _lit(value: str) -> str:
    return "'" + value.replace("'", "''") + "'"


def _title_for(index: int, tag: str) -> str:
    base = BASES[index % 5] if index % 5 == 0 else ("Quần" if index % 7 == 3 else "Phụ kiện")
    if base == "Áo thun" and index % 2:
        base = "ÁO THUN"
    return f"{base} {tag}{index:02d}"


def _seed_listings(w: s.OicWorld, published: int, drafts: int) -> None:
    _seller(w)
    total = published + drafts
    tag = _d(w)["tag"]
    pattern = [
        ("LISTING_STATUS_DRAFT" if i % 3 == 2 else "LISTING_STATUS_PUBLISHED") for i in range(total)
    ]
    assert pattern.count("LISTING_STATUS_DRAFT") == drafts

    def create(i: int) -> dict[str, Any]:
        title = _title_for(i, tag)
        return {
            "id": _create_listing(w, title, pattern[i]),
            "title": title,
            "status": pattern[i],
            "index": i,
        }

    with ThreadPoolExecutor(SEED_WORKERS) as pool:
        _d(w)["listings"].extend(pool.map(create, range(total)))


def _wait_dashboard_loaded(world: World) -> None:
    page = _page(world)
    wait_streamed(world.page, timeouts.NAVIGATION)
    expect(page.kpi_row).to_be_visible(timeout=timeouts.NAVIGATION)


# ── seeding ──────────────────────────────────────────────────────────────


@given(parsers.parse("a logged-in seller owns {pub:d} published and {dr:d} draft listings"))
def seller_with_listings(world: World, ssp: s.OicWorld, pub: int, dr: int) -> None:
    _seed_listings(ssp, pub, dr)
    _login(world, ssp)


# ── navigation ───────────────────────────────────────────────────────────


@when("the seller opens the dashboard")
def open_dashboard(world: World) -> None:
    _page(world).open("/seller")
    _wait_dashboard_loaded(world)


@when(parsers.parse('the seller clicks "{name}"'))
def click_link(world: World, name: str) -> None:
    link = world.page.get_by_role("link", name=name).first
    expect(link).to_be_visible(timeout=timeouts.NAVIGATION)
    link.click()


# ── orders assertions ────────────────────────────────────────────────────


@then(parsers.parse('the page shows "{text}" with a "{link}" link to "{path}"'))
def empty_state(world: World, text: str, link: str, path: str) -> None:
    expect(world.page.get_by_text(text, exact=True)).to_be_visible(timeout=timeouts.NAVIGATION)
    target = world.page.get_by_role("link", name=link)
    expect(target).to_be_visible()
    href = target.get_attribute("href") or ""
    assert href.rstrip("/").endswith(path.rstrip("/")) and "?" not in href, href


# ── dashboard assertions ─────────────────────────────────────────────────
# ── outages ──────────────────────────────────────────────────────────────
def _wait_ready(w: s.OicWorld, timeout_s: float = 90.0) -> None:
    seller = _seller(w)
    probes = [
        lambda: s.post(w, seller, s.ORDER, "ListSellerOrders", {}).status_code == 200,
        lambda: s.post(w, seller, s.LISTING, "ListMyListings", {}).status_code == 200,
        lambda: (
            s.post(
                w, seller, s.CART, "AddToCart", {"listingId": str(uuid.uuid4()), "quantity": 1}
            ).status_code
            not in (502, 503, 504)
        ),
    ]
    deadline = time.monotonic() + timeout_s
    for probe in probes:
        while True:
            try:
                if probe():
                    break
            except httpx.HTTPError:
                pass
            if time.monotonic() >= deadline:
                raise TimeoutError("stopped service did not come back through the gateway")
            time.sleep(1)


def _container(env: str, service: str) -> str:
    key = service.upper().replace("-", "_")
    default = f"agora-{service}-1"
    return os.getenv(env) or os.getenv(f"PLP_{key}_CONTAINER") or default


def _stop(world: World, w: s.OicWorld, env: str, service: str) -> None:
    restore = stop_container(_container(env, service))

    def back() -> None:
        restore()
        _wait_ready(w)

    world.add_cleanup(back)


@given("listing is stopped")
@when("listing is stopped")
def domain_down(world: World, ssp: s.OicWorld) -> None:
    _stop(world, ssp, "LISTING_CONTAINER", "listing")


# ── pickers ──────────────────────────────────────────────────────────────
@when(
    parsers.parse('the seller fills the bundle "{name}" priced {price:d} and presses "Tạo combo"')
)
def create_bundle(world: World, name: str, price: int) -> None:
    page = _page(world)
    page.bundle_name.fill(name)
    page.bundle_price.fill(str(price))
    page.create_bundle.click()


# ── logs and storage ─────────────────────────────────────────────────────


# ── NFR ──────────────────────────────────────────────────────────────────
