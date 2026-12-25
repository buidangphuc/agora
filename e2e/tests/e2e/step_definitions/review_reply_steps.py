"""Steps of the seller reply to a review (change review-seller-reply)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import seller_reviews_page as ui
from src.pages.seller_reviews_page import SellerReviewsPage
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.d1_pdp_steps import (
    BASE,
    _listing_id,
    _seed,
    _seed_verified_review,
    _x,
)
from tests.e2e.support import review_order_support as ros
from tests.e2e.support.world import World


@given(parsers.parse('a listing whose seller has a review of {stars:d} stars "{comment}"'))
def listing_with_review(world: World, stars: int, comment: str) -> None:
    _seed(world)
    _seed_verified_review(world, stars, comment)
    world.context.add_cookies(session_cookies(world.settings, _x(world)["pdp_seller_token"]))
    base = world.settings.seller_base_url.rstrip("/")
    world.page.goto(f"{base}/seller/{_listing_id(world)}/reviews", wait_until="domcontentloaded")
    expect(SellerReviewsPage(world.page).items).to_have_count(1, timeout=timeouts.NAVIGATION)


@when(parsers.parse('the seller replies "{body}" on the reviews page of the listing'))
def seller_replies(world: World, body: str) -> None:
    _x(world)["reply_body"] = body
    SellerReviewsPage(world.page).reply(body)


@then("the reply is refused because of its text")
def reply_refused(world: World) -> None:
    page = SellerReviewsPage(world.page)
    expect(page.page.get_by_text(ui.REFUSED)).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.field).to_have_value(_x(world)["reply_body"])
    assert "reply" not in ros.list_reviews(_listing_id(world))["reviews"][0]


@then("the reviews page shows the reply and offers no second one")
def reply_shown_to_seller(world: World) -> None:
    page = SellerReviewsPage(world.page)
    expect(page.items.first.get_by_text(_x(world)["reply_body"])).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(page.page.get_by_role("button", name=ui.SEND, exact=True)).to_have_count(0)


@then("a second reply through the gateway is refused as already existing")
def second_reply_refused(world: World) -> None:
    review = ros.list_reviews(_listing_id(world))["reviews"][0]
    res = ros.post(
        _x(world)["pdp_seller_token"],
        ros.ENGAGEMENT,
        "ReplyToReview",
        {"reviewId": review["id"], "body": "Nói thêm"},
    )
    assert res.json().get("code") == "already_exists", res.text[:300]


@when("a guest opens the product page of that listing")
def guest_opens_product(world: World) -> None:
    world.context.clear_cookies()
    goto_streamed(world.page, f"{BASE}/listing/{_listing_id(world)}")


@then(parsers.parse('the review "{comment}" shows the reply of the shop'))
def product_page_shows_reply(world: World, comment: str) -> None:
    item = world.page.get_by_test_id("review-item").filter(has_text=comment)
    expect(item.get_by_test_id("review-reply")).to_contain_text(
        _x(world)["reply_body"], timeout=timeouts.NAVIGATION
    )
