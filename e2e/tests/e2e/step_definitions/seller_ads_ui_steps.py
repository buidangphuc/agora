"""UI steps for seller-ads-ui (initiative monetization).

Campaigns are created, clicked and paused through the gateway (steps reused from the sponsored
ads and campaign management bindings); the browser is signed in by injecting the seller's session
cookie and reads /seller/ads.
"""

from __future__ import annotations

from playwright.sync_api import Locator, expect
from pytest_bdd import parsers, then, when

from src.constants import timeouts
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.ad_campaign_management_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.sponsored_ads_steps import _x
from tests.e2e.support.apps import app_url
from tests.e2e.support.world import World

ADS_PATH = "/seller/ads"


def _sign_in(world: World, token: str) -> None:
    world.context.clear_cookies()
    world.context.add_cookies(session_cookies(world.settings, token))
    world.service_factory.set_token(token)


def _open(world: World) -> None:
    world.page.goto(app_url(world.settings, ADS_PATH), wait_until="domcontentloaded")


def _data_rows(world: World) -> Locator:
    return world.page.get_by_role("row").filter(has=world.page.get_by_role("cell"))


def _row(world: World) -> Locator:
    rows = _data_rows(world)
    expect(rows.first).to_be_visible(timeout=timeouts.NAVIGATION)
    return rows.first


@when("the seller opens the ads page in the seller app")
def seller_opens(world: World) -> None:
    _sign_in(world, _x(world)["ad_seller"])
    _open(world)


@when("the seller reloads the ads page")
def seller_reloads(world: World) -> None:
    world.page.reload(wait_until="domcontentloaded")


@when(parsers.parse('the seller activates "{label}" on the campaign row'))
def activate(world: World, label: str) -> None:
    _row(world).get_by_role("button", name=label, exact=True).click()


@then(parsers.parse('the campaign row shows the status "{status}" and the button "{button}"'))
def row_status(world: World, status: str, button: str) -> None:
    row = _row(world)
    expect(row.get_by_role("button", name=button, exact=True)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(row).to_contain_text(status)
