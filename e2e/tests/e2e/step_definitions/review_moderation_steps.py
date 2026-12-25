"""Review moderation in the admin app (change admin-review-moderation).

The listing and its reviews come from the PDP seeding helpers (one completed order per review), the
report from a fresh buyer through the gateway. The outcome is read on the admin page, on the buyer
product page and back through the gateway (`ListReviews`, `QueryAuditLog`).
"""

from __future__ import annotations

import re

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import AuthService
from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.models import User
from src.pages import admin_reviews_page as ui
from src.pages.admin_moderation_page import AdminModerationPage
from src.pages.admin_reviews_page import AdminReviewsPage
from src.utils import data as fake
from src.utils import get_test_data_manager
from tests.e2e.flows import login_via_api
from tests.e2e.flows.auth_flow import admin_url
from tests.e2e.step_definitions.d1_pdp_steps import (
    BASE,
    _listing_id,
    _seed,
    _seed_verified_review,
    _x,
)
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support import audit_support as aud
from tests.e2e.support import report_support as rs
from tests.e2e.support import review_order_support as ros
from tests.e2e.support.data_export_support import record_consents
from tests.e2e.support.world import World


def _stored(world: World) -> list[dict]:
    return ros.list_reviews(_listing_id(world)).get("reviews", [])


def _buyer_items(world: World) -> Locator:
    return world.page.get_by_test_id("review-item")


@given("a listing with verified reviews of 5, 3 and 1 stars")
def listing_with_reviews(world: World) -> None:
    _seed(world)
    for stars in (5, 3, 1):
        _seed_verified_review(world, stars, f"Review {stars} sao")


@given("a buyer has reported that listing")
def buyer_reported(world: World) -> None:
    username = fake.unique_username("revmod_buyer")
    token = AuthService().register(username, get_settings().seed_password, "buyer")
    rs.wait_seller_listing_known(_listing_id(world))
    reporter = User(username, get_settings().seed_password, "buyer", token=token)
    ros.ok(rs.create_report(reporter, _listing_id(world), "scam", "Đánh giá spam"))


@given("the seeded admin is signed in")
def admin_signed_in(world: World) -> None:
    login_via_api(world, get_test_data_manager().get_user_by_role("admin"))


@when(parsers.parse('the admin follows "{link}" from the report of that listing'))
def follow_report_link(world: World, link: str) -> None:
    world.page.goto(admin_url(world, "/admin/cases?tab=reports"), wait_until="domcontentloaded")
    row = AdminModerationPage(world.page).find_row(_listing_id(world))
    assert row is not None, "the report of the listing is not in the open reports"
    row.get_by_role("link", name=link, exact=True).click()
    world.page.wait_for_url(
        re.compile(rf"/admin/reviews\?listing={re.escape(_listing_id(world))}$"),
        timeout=timeouts.NAVIGATION,
    )


@then(parsers.parse("the admin page lists the {count:d} reviews of that listing"))
def admin_lists(world: World, count: int) -> None:
    page = AdminReviewsPage(world.page)
    expect(page.rows).to_have_count(count, timeout=timeouts.NAVIGATION)
    stored = _stored(world)
    assert len(stored) == count, stored
    for review in stored:
        expect(page.row(review["comment"])).to_have_count(1)


@when(parsers.parse('the admin hides the review "{comment}" with the reason "{reason}"'))
def admin_hides(world: World, comment: str, reason: str) -> None:
    found = [r for r in _stored(world) if r.get("comment") == comment]
    assert len(found) == 1, found
    _x(world)["revmod_hidden"] = found[0]
    page = AdminReviewsPage(world.page)
    page.press(page.row(comment), ui.HIDE)
    expect(page.dialog).to_be_visible(timeout=timeouts.NAVIGATION)
    page.dialog.get_by_label(ui.REASON_FIELD).fill(reason)
    page.press(page.dialog, ui.CONFIRM)


@then(parsers.parse("the hidden review leaves the admin list and {count:d} reviews remain"))
def leaves_admin_list(world: World, count: int) -> None:
    page = AdminReviewsPage(world.page)
    expect(page.page.get_by_text(ui.HIDDEN_TOAST).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.dialog).to_have_count(0, timeout=timeouts.NAVIGATION)
    expect(page.rows).to_have_count(count, timeout=timeouts.NAVIGATION)
    expect(page.row(_x(world)["revmod_hidden"]["comment"])).to_have_count(0)


@then("the hidden review is no longer returned by the reviews API")
def hidden_not_in_api(world: World) -> None:
    ids = [r["id"] for r in _stored(world)]
    assert _x(world)["revmod_hidden"]["id"] not in ids, ids
    assert len(ids) == 2, ids


@then(
    parsers.parse(
        'the audit log holds one "{action}" event by the admin with the reason "{reason}"'
    )
)
def audit_event(world: World, action: str, reason: str) -> None:
    aud.assert_one_event(
        world,
        target_type="review",
        target_id=_x(world)["revmod_hidden"]["id"],
        action=action,
        actor_id=_principal_id(world.state.current_user.token),
        metadata={"reason": reason, "listing_id": _listing_id(world)},
    )


@when(parsers.parse('the admin shows that review again from "{view}" with the reason "{reason}"'))
def admin_shows_again(world: World, view: str, reason: str) -> None:
    page = AdminReviewsPage(world.page)
    expect(page.dialog).to_have_count(0, timeout=timeouts.NAVIGATION)
    page.page.get_by_role("link", name=view, exact=True).click()
    row = page.hidden_rows.filter(has_text=_x(world)["revmod_hidden"]["comment"])
    expect(row).to_have_count(1, timeout=timeouts.NAVIGATION)
    page.press(row, ui.SHOW)
    page.show_dialog.get_by_label(ui.SHOW_REASON_FIELD).fill(reason)
    page.press(page.show_dialog, ui.SHOW_DIALOG)


@then("no hidden review is left in the admin list")
def hidden_list_is_empty(world: World) -> None:
    page = AdminReviewsPage(world.page)
    expect(page.page.get_by_text(ui.SHOWN_TOAST).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.hidden_rows).to_have_count(0, timeout=timeouts.NAVIGATION)
    expect(page.page.get_by_text(ui.NO_REVIEW)).to_be_visible()


@then(parsers.parse('the page shows all {count:d} reviews and an average of "{average}"'))
def buyer_page_shows_all(world: World, count: int, average: str) -> None:
    expect(_buyer_items(world)).to_have_count(count, timeout=timeouts.NAVIGATION)
    shown = _x(world)["revmod_hidden"]["comment"]
    expect(_buyer_items(world).filter(has_text=shown)).to_have_count(1)
    expect(world.page.get_by_test_id("review-summary")).to_contain_text(average)


@when("a guest opens that listing page")
def guest_opens(world: World) -> None:
    world.context.clear_cookies()
    goto_streamed(world.page, f"{BASE}/listing/{_listing_id(world)}")


@then(parsers.parse('the page shows the other {count:d} reviews and an average of "{average}"'))
def buyer_page_shows_rest(world: World, count: int, average: str) -> None:
    expect(_buyer_items(world)).to_have_count(count, timeout=timeouts.NAVIGATION)
    hidden = _x(world)["revmod_hidden"]["comment"]
    expect(_buyer_items(world).filter(has_text=hidden)).to_have_count(0)
    summary = world.page.get_by_test_id("review-summary")
    expect(summary).to_contain_text(average)
    expect(summary).to_contain_text(f"từ {count} đánh giá đã mua hàng")


@when("the admin opens that listing page")
def admin_opens(world: World) -> None:
    admin = login_via_api(world, get_test_data_manager().get_user_by_role("admin"))
    record_consents(
        {"token": admin.token}, ["CONSENT_PURPOSE_TERMS", "CONSENT_PURPOSE_PRIVACY_POLICY"]
    )
    goto_streamed(world.page, f"{BASE}/listing/{_listing_id(world)}")


@then(parsers.parse("the {count:d} reviews are listed without a hide control"))
def no_hide_control(world: World, count: int) -> None:
    expect(_buyer_items(world)).to_have_count(count, timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_test_id("hide-review")).to_have_count(0)
    expect(_buyer_items(world).get_by_role("button", name=ui.HIDE, exact=True)).to_have_count(0)
