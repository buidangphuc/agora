"""Steps for admin/insight_and_referral_teams.feature (change admin-scope-removal)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.cockpit_page import CockpitPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

QUERY_AUDIT_LOG = "/platform.audit.v1.AuditService/QueryAuditLog"
LIST_HELD_REWARDS = "/platform.referral.v1.ReferralService/ListHeldRewards"
REFERRALS = "/admin/referrals"
REPORT_PANELS = (
    "insights_accounts",
    "insights_placements",
    "insights_retention",
    "insights_experiments",
    "insights_ai_surfaces",
)


def _bag(world: World) -> dict:
    return world.state.extra.setdefault("remaining_teams", {})


def _open(world: World, path: str) -> None:
    sign_in_admin_app(world, _bag(world)["member"]["token"])
    goto_streamed(world.page, admin_url(world, path))


@given(parsers.parse('an insight team member with "{permissions}"'))
@given(parsers.parse('a referral team member with "{permissions}"'))
def team_member(world: World, permissions: str) -> None:
    _bag(world)["member"] = st.create_member_through_gateway(
        aud.admin_token(world), permissions.split()
    )


@when("the insight member opens the admin app")
def open_app(world: World) -> None:
    _open(world, "/admin")


@when(parsers.parse('the referral member opens "{path}" in the admin app'))
def open_path(world: World, path: str) -> None:
    _open(world, path)


@then("the cockpit is shown with its reports")
def cockpit_with_reports(world: World) -> None:
    page = CockpitPage(world.page)
    expect(world.page).to_have_url(
        re.compile(re.escape(admin_url(world, page.path)) + r"(\?.*)?$"),
        timeout=timeouts.NAVIGATION,
    )
    expect(page.red_metrics_radar.first).to_be_visible(timeout=timeouts.NAVIGATION)
    for panel in REPORT_PANELS:
        expect(world.page.get_by_test_id(panel)).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse('the insight member reads "{message}" on "{path}"'))
@then(parsers.parse('the referral member reads "{message}" on "{path}"'))
def page_refused(world: World, message: str, path: str) -> None:
    _open(world, path)
    expect(world.page.get_by_text(message).first).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the insight member's QueryAuditLog and ListHeldRewards calls answer HTTP 403")
def calls_refused(world: World) -> None:
    for procedure in (QUERY_AUDIT_LOG, LIST_HELD_REWARDS):
        resp = ue.call(procedure, {}, _bag(world)["member"]["token"])
        assert resp.status_code == 403, f"{procedure} {resp.status_code} {resp.text[:300]}"


@then("the browser is on the referral rewards page with its list")
def referral_list(world: World) -> None:
    expect(world.page).to_have_url(admin_url(world, REFERRALS), timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_role("heading", name="Thưởng giới thiệu", exact=True)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(world.page.get_by_role("navigation", name="Lọc thưởng giới thiệu")).to_be_visible()
    expect(
        world.page.get_by_role("table").or_(world.page.get_by_text("Không có thưởng nào.")).first
    ).to_be_visible(timeout=timeouts.NAVIGATION)
