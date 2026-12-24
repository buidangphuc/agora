"""Steps for frontend/review_integrity_ui.feature (frontend-review-integrity).

Listings and sellers come from the PDP seeding helpers; reviews are created through completed
orders (`review_order_support`).
The only review entry point in the UI is "Đánh giá" on a completed order at /account/orders.
"""

from __future__ import annotations

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.models import User
from tests.e2e.step_definitions.d1_pdp_steps import (
    BASE,
    _listing_id,
    _seed,
    _sign_in,
    _x,
)
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support import review_order_support as ros
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _seller(world: World) -> User:
    return User("ri-seller", SETTINGS.seed_password, "seller", token=_x(world)["pdp_seller_token"])


def _reviews(world: World) -> Locator:
    return world.page.locator("#reviews")


def _items(world: World) -> Locator:
    return world.page.get_by_test_id("review-item")


def _open_listing(world: World) -> None:
    goto_streamed(world.page, f"{BASE}/listing/{_listing_id(world)}")
    expect(world.page.locator("h1").first).to_be_visible(timeout=timeouts.NAVIGATION)


# ── Givens ───────────────────────────────────────────────────────────────
@given("a listing and a signed-in buyer with a completed order for it")
def buyer_completed_order(world: World) -> None:
    _seed(world)
    _sign_in(world)
    buyer = world.state.current_user
    _x(world)["ri_order_id"] = ros.completed_order_for(
        world, buyer, _seller(world), _listing_id(world)
    )


@given("the buyer already reviewed that order item through the API")
def buyer_already_reviewed(world: World) -> None:
    buyer = world.state.current_user
    ros.ok(
        ros.create_review(
            buyer.token, _listing_id(world), 5, "Đánh giá lần một", _x(world)["ri_order_id"]
        )
    )


# ── Reviewing from the orders page ───────────────────────────────────────
@when(
    parsers.parse('the buyer reviews the order item with {stars:d} stars and the comment "{text}"')
)
def review_order_item(world: World, stars: int, text: str) -> None:
    world.page.goto(f"{BASE}/account/orders", wait_until="domcontentloaded")
    button = world.page.get_by_role("button", name="Đánh giá").first
    expect(button).to_be_visible(timeout=timeouts.NAVIGATION)
    button.click()
    dialog = world.page.get_by_role("dialog", name="Đánh giá sản phẩm")
    expect(dialog).to_be_visible()
    dialog.locator(f'label:has(input[aria-label="{stars} sao"])').click()
    dialog.get_by_label("Nhận xét chi tiết").fill(text)
    _x(world)["ri_dialog"] = dialog
    _x(world)["ri_comment"] = text
    dialog.get_by_role("button", name="Hoàn thành").click()


@then(parsers.parse('a success toast "{text}" shows and the review modal closes'))
def review_success(world: World, text: str) -> None:
    toast = world.page.get_by_role("status").filter(has_text=text)
    expect(toast.first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_role("dialog")).to_have_count(0, timeout=timeouts.NAVIGATION)


@then(
    "the listing page shows that review with the verified purchase badge and no write-review button"
)
def review_listed_verified(world: World) -> None:
    _open_listing(world)
    item = _items(world).filter(has_text=_x(world)["ri_comment"])
    expect(item).to_have_count(1, timeout=timeouts.NAVIGATION)
    expect(item.get_by_test_id("verified-purchase")).to_have_text("✓ Đã mua hàng")
    expect(item.get_by_test_id("unverified-purchase")).to_have_count(0)
    expect(_reviews(world).get_by_test_id("write-review")).to_have_count(0)


@then(parsers.parse('the review modal stays open showing "{text}"'))
def modal_error(world: World, text: str) -> None:
    dialog = _x(world)["ri_dialog"]
    expect(dialog.get_by_text(text)).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(dialog).to_be_visible()


@then("only one review by the buyer is stored for the listing")
def one_review_stored(world: World) -> None:
    buyer_id = _principal_id(world.state.current_user.token)
    mine = [
        r
        for r in ros.list_reviews(_listing_id(world)).get("reviews", [])
        if r.get("userId") == buyer_id
    ]
    assert len(mine) == 1, f"expected one stored review by the buyer, got {mine}"
