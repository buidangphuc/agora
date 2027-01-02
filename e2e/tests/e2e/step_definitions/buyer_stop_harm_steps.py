"""Steps for frontend/buyer_stop_harm.feature (change buyer-stop-harm)."""

from __future__ import annotations

import re
from urllib.parse import parse_qs, urlparse

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.constants import timeouts
from tests.e2e.support import agr_support as a
from tests.e2e.support import cart_selection_support as cs
from tests.e2e.support import d2_support as d2
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

BUY_BUTTON = "Mua Ngay"


def base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def token(world: World) -> str:
    return world.state.extra["d2_buyer"].token


@given("a bsh buyer already has another listing in the cart")
def other_line(world: World) -> None:
    user = d2.seed_buyer(world)
    shop = d2.seed_shop(price=100_000, stock=50)
    cs.add(user.token, shop["listing_id"])


@given("the assistant returns a bsh listing for its title word")
def assistant_listing(world: World) -> None:
    word = a.word(world)
    a.publish(world, "bsh", f"{word} kettle", price=150_000, stock=5)
    a.wait_returned(world, word, "bsh")


@given("the bsh browser is a phone")
def phone(world: World) -> None:
    world.page.set_viewport_size({"width": 375, "height": 812})


@when("the bsh buyer asks the assistant and buys that card")
def ask_and_buy(world: World) -> None:
    page = world.page
    title = s.listing(world, "bsh").title
    page.goto(f"{base(world)}/assistant", wait_until="domcontentloaded")
    page.wait_for_load_state("networkidle")
    page.get_by_placeholder(re.compile("Nhập câu hỏi")).fill(a.word(world))
    page.get_by_role("button", name=re.compile("Gửi")).click()
    card = (
        page.locator("div")
        .filter(has=page.get_by_role("heading", name=title, exact=True))
        .filter(has=page.get_by_role("button", name=BUY_BUTTON))
        .last
    )
    card.get_by_role("button", name=BUY_BUTTON).click(timeout=timeouts.NAVIGATION)


@when("the bsh buyer opens the cart and unticks every line")
def untick_all(world: World) -> None:
    page = world.page
    page.goto(f"{base(world)}/cart", wait_until="domcontentloaded")
    page.wait_for_load_state("networkidle")
    boxes = page.get_by_test_id("cart-shop-group").get_by_role("checkbox")
    expect(boxes.first).to_be_checked(timeout=timeouts.DEFAULT)
    boxes.first.uncheck()
    expect(boxes.first).not_to_be_checked()


@then("the bsh checkout holds exactly one unit of that listing")
def checkout_one(world: World) -> None:
    world.page.wait_for_url(re.compile(r".*/checkout\?items="), timeout=timeouts.NAVIGATION)
    listing = s.listing(world, "bsh").id
    lines = [i for i in cs.cart_items(token(world)) if i.get("listingId") == listing]
    assert len(lines) == 1 and lines[0]["quantity"] == 1, lines
    chosen = parse_qs(urlparse(world.page.url).query)["items"]
    assert chosen == [lines[0]["id"]], (chosen, lines)


@then("the bsh bar asks for a product above the disabled buy button")
def bar_says_why(world: World) -> None:
    bar = world.page.get_by_test_id("mobile-summary-bar")
    reason = bar.get_by_text("Hãy chọn sản phẩm để mua")
    button = bar.get_by_role("button", name="Mua hàng")
    expect(reason).to_be_visible(timeout=timeouts.DEFAULT)
    expect(button).to_be_disabled()
    above, below = reason.bounding_box(), button.bounding_box()
    assert above["y"] + above["height"] <= below["y"], (above, below)


@then("the bsh chat bubble stands above the bar")
def bubble_above(world: World) -> None:
    bubble = world.page.get_by_role("link", name="Mở hộp thư tin nhắn và hỗ trợ")
    expect(bubble).to_be_visible(timeout=timeouts.DEFAULT)
    bar = world.page.get_by_test_id("mobile-summary-bar")
    above, below = bubble.bounding_box(), bar.bounding_box()
    assert above["y"] + above["height"] <= below["y"], (above, below)
