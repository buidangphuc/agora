"""Binds notification/mark_read.feature (mark one, mark all, per-user isolation)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, scenarios, then, when

from src.api.services import NotificationService
from src.constants import PageName, timeouts
from src.models import User
from src.pages import NotificationsPage
from tests.e2e.step_definitions.notification_alert_steps import (
    _DELIVERY_POLL_SECONDS,
    _login_fresh_buyer,
    _poll_for_notification,
    _register_buyer,
    _seed_seller_and_listing,
    _subscribe_alert,
    _update_listing,
)
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

scenarios("notification/mark_read.feature")


def _unread_count(user: User) -> int:
    return NotificationService(token=user.token).unread_count()


def _center(world: World) -> NotificationsPage:
    return NotificationsPage(world.page)


@given("two buyers who each hold two unread price-drop notifications")
def two_buyers_with_unread(world: World) -> None:
    seeded = [_seed_seller_and_listing(world) for _ in range(2)]
    first = _login_fresh_buyer(world)
    second = _register_buyer(world, "alert_other")
    for _seller, listing in seeded:
        for buyer in (first, second):
            _subscribe_alert(world, buyer.token, listing.listing_id, "price_drop")
    for seller, listing in seeded:
        _update_listing(world, seller.token, listing.listing_id, price=500_000)
    for _seller, listing in seeded:
        for buyer in (first, second):
            assert _poll_for_notification(
                world, "price_drop", listing.listing_id, _DELIVERY_POLL_SECONDS, buyer.token
            ), f"no price_drop notification within {_DELIVERY_POLL_SECONDS}s"
    assert _unread_count(first) == 2
    assert _unread_count(second) == 2
    world.state.extra["first_buyer"] = first
    world.state.extra["second_buyer"] = second


@when("the first buyer opens one of the unread notifications")
def open_one(world: World) -> None:
    world.navigate_to(PageName.NOTIFICATIONS)
    center = _center(world)
    expect(center.unread_items).to_have_count(2, timeout=timeouts.NAVIGATION)
    row = center.unread_items.first
    center.wait_until_interactive(row)
    world.state.extra["opened_href"] = row.get_attribute("href")
    row.click()


@then("the browser shows the listing of that notification")
def shows_listing(world: World) -> None:
    href = world.state.extra["opened_href"]
    assert href.startswith("/listing/"), href
    world.page.wait_for_url(f"**{href}*", timeout=timeouts.NAVIGATION)


@when("the first buyer goes back to the notifications center")
def go_back_to_center(world: World) -> None:
    world.page.go_back(wait_until="domcontentloaded")
    world.page.wait_for_url("**/notifications", timeout=timeouts.NAVIGATION)


@then(parsers.parse("the notifications center shows {count:d} unread notification"))
def shows_unread(world: World, count: int) -> None:
    center = _center(world)
    expect(center.notification_items).to_have_count(2, timeout=timeouts.NAVIGATION)
    expect(center.unread_items).to_have_count(count, timeout=timeouts.NAVIGATION)


@when("the first buyer marks all notifications as read")
def mark_all(world: World) -> None:
    center = _center(world)
    center.wait_until_interactive(center.mark_all_read_button)
    center.mark_all_read_button.click()


@then("the notifications center shows no unread notification")
def shows_none_unread(world: World) -> None:
    center = _center(world)
    expect(center.mark_all_read_button).to_have_count(0, timeout=timeouts.NAVIGATION)
    expect(center.notification_items).to_have_count(2)
    expect(center.unread_items).to_have_count(0)


@then("the unread count of the first buyer is 0")
def first_count_zero(world: World) -> None:
    assert _unread_count(world.state.extra["first_buyer"]) == 0


@then("the first buyer is refused when marking a notification of the second buyer as read")
def foreign_notification_refused(world: World) -> None:
    first, second = world.state.extra["first_buyer"], world.state.extra["second_buyer"]
    foreign = NotificationService(token=second.token).list_notifications()[0]["id"]
    resp = ue.call(
        "/platform.notification.v1.NotificationService/MarkAsRead", {"id": foreign}, first.token
    )
    assert (resp.status_code, ue.code_of(resp)) == (404, "not_found"), resp.text


@then("the unread count of the second buyer is still 2")
def second_count_unchanged(world: World) -> None:
    assert _unread_count(world.state.extra["second_buyer"]) == 2
