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
from tests.e2e.support import review_order_support as ros
from tests.e2e.support.listing_images import PNG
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


@when(
    parsers.parse(
        'the buyer reviews the order item with an uploaded picture and the comment "{text}"'
    )
)
def review_with_picture(world: World, text: str) -> None:
    world.page.goto(f"{BASE}/account/orders", wait_until="domcontentloaded")
    button = world.page.get_by_role("button", name="Đánh giá").first
    expect(button).to_be_visible(timeout=timeouts.NAVIGATION)
    button.click()
    dialog = world.page.get_by_role("dialog", name="Đánh giá sản phẩm")
    expect(dialog).to_be_visible()
    dialog.locator('label:has(input[aria-label="5 sao"])').click()
    dialog.get_by_label("Nhận xét chi tiết").fill(text)
    _x(world)["ri_comment"] = text
    with world.page.expect_response(
        lambda r: r.request.method == "PUT", timeout=timeouts.NAVIGATION
    ) as upload:
        dialog.locator('input[type="file"]').set_input_files(
            {"name": "review.png", "mimeType": "image/png", "buffer": PNG}
        )
    assert upload.value.ok, f"the store answered {upload.value.status}"
    expect(dialog.locator('[data-upload="done"]')).to_have_count(1, timeout=timeouts.NAVIGATION)
    dialog.get_by_role("button", name="Hoàn thành").click()


@then("the listing page shows that review with its picture loaded from the store")
def review_listed_with_picture(world: World) -> None:
    _open_listing(world)
    item = _items(world).filter(has_text=_x(world)["ri_comment"])
    expect(item).to_have_count(1, timeout=timeouts.NAVIGATION)
    picture = item.get_by_role("img", name="Ảnh đánh giá")
    picture.scroll_into_view_if_needed()
    expect(picture).to_have_js_property("naturalWidth", 1, timeout=timeouts.NAVIGATION)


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
