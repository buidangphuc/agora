"""Binds order/order_follows_parcel.feature (change order-follows-parcel)."""

from playwright.sync_api import expect
from pytest_bdd import parsers, scenarios, then, when

from src.constants import timeouts
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.d2_orders_steps import open_detail
from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import parcel_support
from tests.e2e.support.world import World

scenarios("order/order_follows_parcel.feature")


@when(parsers.parse('staff deliver the parcel of the order for "{buyer}"'))
def when_delivered(oic, buyer):  # noqa: F811
    parcel_support.deliver((oic.orders["order"], oic.actors[buyer].token))


@when("staff fail every delivery attempt and bring the parcel back")
def when_sent_back(oic):  # noqa: F811
    parcel_support.send_back(oic.orders["order"])


@then(parsers.parse('the order page of "{buyer}" shows "{text}" in its timeline'))
def then_timeline(world: World, oic, buyer, text):  # noqa: F811
    world.context.add_cookies(session_cookies(world.settings, oic.actors[buyer].token))
    open_detail(world, oic.orders["order"])
    expect(world.page.get_by_test_id("order-timeline")).to_contain_text(
        text, timeout=timeouts.NAVIGATION
    )


@then(parsers.parse('the order of "{buyer}" is cancelled because its parcel came back'))
def then_parcel_returned(oic, buyer):  # noqa: F811
    order = s.get_order(oic, oic.actors[buyer], oic.orders["order"])
    assert order.get("cancelReason") == "CANCEL_REASON_PARCEL_RETURNED", order
