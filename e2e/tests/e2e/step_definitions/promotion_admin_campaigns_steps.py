"""Steps for promo/promotion_admin_campaigns.feature (change promotion-admin-campaigns).

The admin app is driven in the browser; stored state is read back with ListCampaigns through the
gateway.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages.admin_campaigns_page import AdminCampaignsPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support import admin_campaigns_support as ac
from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return ac.state(world)


def _stored(world: World, campaign_id: str) -> dict:
    campaign = ac.find(_x(world)["admin"], campaign_id)
    assert campaign is not None, f"campaign {campaign_id} is not in the admin list"
    return campaign


# ── Givens ───────────────────────────────────────────────────────────────
@given("the seeded admin for the campaign admin checks")
def seeded_admin(world: World) -> None:
    st = _x(world)
    st["admin"] = aud.admin_token(world)
    st["admin_id"] = ac.av.vs.token_sub(st["admin"])


@given("a seller with a published listing for the campaign admin checks")
def seller_with_listing(world: World) -> None:
    st = _x(world)
    st["seller"] = world.service_factory.auth.register(
        fake.unique_username("ac_seller"), world.settings.seed_password, "seller"
    )
    st["listing"] = ac.make_listing(world, st["seller"])


@given("an active campaign on the listing")
def active_campaign(world: World) -> None:
    st = _x(world)
    st["campaign"] = ac.seller_campaign(st["seller"], st["listing"])


# ── Whens ────────────────────────────────────────────────────────────────


# ── Thens ────────────────────────────────────────────────────────────────


@then(parsers.parse('the campaign is still "{status}"'))
def campaign_still(world: World, status: str) -> None:
    st = _x(world)
    assert _stored(world, st["campaign"]).get("status") == status


# ── Admin app (browser) ──────────────────────────────────────────────────
def _page(world: World) -> AdminCampaignsPage:
    return AdminCampaignsPage(world.page)


@given("an admin is signed in the admin app for the campaign checks")
def ui_signed_in(world: World) -> None:
    from src.utils import get_test_data_manager

    login_via_api(world, get_test_data_manager().get_user_by_role("admin"))


@given("the admin has opened the campaign list screen")
def ui_open_list(world: World) -> None:
    page = _page(world)
    page.navigate()
    page.wait_loaded()


@when(
    parsers.parse('the admin picks the filter "{status}" and confirms cancel on the campaign row')
)
def ui_cancel(world: World, status: str) -> None:
    st = _x(world)
    page = _page(world)
    page.choose_filter(status)
    row = page.find_row(st["listing"], st["campaign"])
    assert row is not None, "the active campaign is not listed under the active filter"
    page.cancel_row(row)


@then("the row shows status cancelled")
def ui_row_cancelled(world: World) -> None:
    st = _x(world)
    page = _page(world)
    page.choose_filter("all")
    row = page.find_row(st["listing"], st["campaign"])
    assert row is not None, "the campaign row is gone from the unfiltered list"
    expect(row).to_contain_text(
        re.compile(r"cancelled|đã h(ủy|uỷ)", re.I), timeout=timeouts.DEFAULT
    )


@then("the active filter no longer lists the campaign")
def ui_not_active(world: World) -> None:
    st = _x(world)
    page = _page(world)
    page.choose_filter("active")
    page.page.wait_for_load_state("networkidle")
    expect(page.row_of(st["listing"], st["campaign"])).to_have_count(0, timeout=timeouts.DEFAULT)


@then(parsers.parse('the stored campaign is "{status}"'))
def stored_campaign(world: World, status: str) -> None:
    campaign_still(world, status)
