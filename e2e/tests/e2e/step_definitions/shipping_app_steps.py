"""Steps for admin/shipping_app.feature (change shipping-app)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from tests.e2e.flows.auth_flow import shipping_url, sign_in_shipping_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import staff_support as st
from tests.e2e.support.world import World


def add_member(world: World, key: str, permissions: list[str]) -> None:
    member = st.create_member_through_gateway(aud.admin_token(world), permissions)
    st.bag(world)[key] = member["token"]


def open_overview(world: World, key: str) -> None:
    world.context.clear_cookies()
    sign_in_shipping_app(world, st.bag(world)[key])
    goto_streamed(world.page, shipping_url(world, "/overview"))


@given("a staff member without the right to see parcels")
def member_without(world: World) -> None:
    add_member(world, "without", st.VOUCHER_PERMISSIONS)


@given("a staff member with the right to see parcels")
def member_with(world: World) -> None:
    add_member(world, "with", ["shipment.view"])


@then(parsers.parse('the shipping app says "{title}" to the first member'))
def refused(world: World, title: str) -> None:
    open_overview(world, "without")
    expect(world.page.get_by_text(title, exact=True)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then(parsers.parse('the shipping app shows "{heading}" to the second member'))
def admitted(world: World, heading: str) -> None:
    open_overview(world, "with")
    expect(world.page.get_by_role("heading", name=heading)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


def menu_link(world: World, label: str):
    menu = world.page.get_by_role("navigation", name="Chuồn Chuồn")
    return menu.get_by_role("link", name=label, exact=True)


@when(parsers.parse('the member opens "{label}" from the menu of the shipping app'))
def open_from_menu(world: World, label: str) -> None:
    open_overview(world, "with")
    menu_link(world, label).click()


@then(parsers.parse('the shipping menu marks "{label}" as the current page'))
def marked(world: World, label: str) -> None:
    expect(world.page.get_by_role("heading", name=label)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(menu_link(world, label)).to_have_attribute("aria-current", "page")
