"""Binds admin/undo_work.feature (feedback-in-apps)."""

from __future__ import annotations

import re

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, scenarios, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.admin_returns_page import AdminReturnsPage
from tests.e2e.flows.auth_flow import admin_url, session_cookies, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import parcel_support
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support import staff_support as st
from tests.e2e.support.oic_order_support import OicWorld
from tests.e2e.support.world import World

scenarios("admin/undo_work.feature")

QUEUE = "/admin/undos?queue=waiting_seller"


def _w(world: World) -> OicWorld:
    return world.state.extra.setdefault("undowork", OicWorld())


def _row(world: World) -> Locator:
    order_id = _w(world).orders["order"]
    return world.page.locator("tbody tr").filter(has_text=f"#{order_id[:8]}").filter(visible=True)


def _open_queue(world: World) -> None:
    goto_streamed(world.page, admin_url(world, QUEUE))
    heading = world.page.get_by_role("heading", name="Việc cần xử lý")
    expect(heading).to_be_visible(timeout=timeouts.NAVIGATION)


def _find_in_queue(world: World) -> Locator:
    _open_queue(world)
    row = _row(world)
    next_page = world.page.get_by_role("link", name="Trang sau").filter(visible=True)
    while row.count() == 0 and next_page.count() > 0:
        url = world.page.url
        next_page.click()
        expect(world.page).not_to_have_url(url, timeout=timeouts.NAVIGATION)
        expect(world.page.locator("tbody tr").filter(visible=True).first).to_be_visible()
    return row


@given("a member with return.view and return.decide who is signed in to the admin app")
def member_signed_in(world: World) -> None:
    parcel_support.staff_token()
    member = st.create_member_through_gateway(
        aud.admin_token(world), ["return.view", "return.decide"]
    )
    _w(world).data["member"] = member
    sign_in_admin_app(world, member["token"])


@given("a buyer with a delivered order")
def delivered_order(world: World) -> None:
    w = _w(world)
    seller = p.seller_with_listing(w, 500_000, "L")
    buyer = p.buyer(w, "buyer")
    order_id, _ = p.place_and_pay(w, buyer, "L")
    ol.ship(w, order_id, seller)
    parcel_support.deliver((order_id, buyer.token))
    w.orders["order"] = order_id


@when("the buyer asks for a return of the order")
def asks_for_a_return(world: World) -> None:
    w = _w(world)
    w.data["return_id"] = r.new_return(w, w.actors["buyer"], w.orders["order"], 100_000)["id"]


@when("the member opens the work page")
def opens_the_work_page(world: World) -> None:
    _open_queue(world)


@then("the return is among the claims that wait")
def is_waiting(world: World) -> None:
    expect(_find_in_queue(world)).to_have_count(1, timeout=timeouts.NAVIGATION)


@when("the member approves it there")
def approves_there(world: World) -> None:
    returns = AdminReturnsPage(world.page)
    button = _row(world).get_by_role("button", name="Duyệt", exact=True)
    returns.wait_until_interactive(button)
    button.click()
    confirm = world.page.get_by_role("button", name=re.compile(r"^Xác nhận duyệt$"))
    confirm.click()
    expect(_row(world)).to_have_count(0, timeout=timeouts.NAVIGATION)


@then("it is no longer among the claims that wait")
def no_longer_waiting(world: World) -> None:
    expect(_find_in_queue(world)).to_have_count(0)


@then("the audit names the member and not the timer for the return")
def audit_names_the_member(world: World) -> None:
    w = _w(world)
    found = aud.events_for(
        world, "return_request", w.data["return_id"], action="return.admin_status_update"
    )
    assert found and {e.get("actorId") for e in found} == {w.data["member"]["user_id"]}, found


@then(parsers.parse('the buyer reads "{badge}" on the order'))
def buyer_reads(world: World, badge: str) -> None:
    w = _w(world)
    world.context.clear_cookies()
    world.context.add_cookies(session_cookies(world.settings, w.actors["buyer"].token))
    url = f"{world.settings.base_url.rstrip('/')}/account/orders/{w.orders['order']}?tab=returns"
    goto_streamed(world.page, url)
    shown = world.page.get_by_test_id("undo-badge").filter(visible=True)
    expect(shown).to_have_text(badge, timeout=timeouts.NAVIGATION)
