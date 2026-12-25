"""Binds admin/account_numbers.feature (change account-numbers)."""

from __future__ import annotations

import httpx
from playwright.sync_api import expect
from pytest_bdd import given, scenarios, then, when

from src.constants import timeouts
from src.pages import CockpitPage
from tests.e2e.flows.auth_flow import sign_in_admin_app
from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

scenarios("admin/account_numbers.feature")

STATS = f"{ue.IDENTITY}.AccountAdminService/GetAccountStats"
RECORD_CONSENT = f"{ue.IDENTITY}.PrivacyService/RecordConsent"
PERSONALIZATION = "CONSENT_PURPOSE_PERSONALIZATION"


def _numbers(world: World) -> dict[str, int]:
    resp = ue.call(STATS, {"weeks": 1}, ue.admin_token(world))
    assert resp.status_code == httpx.codes.OK, f"GetAccountStats: {resp.text[:300]}"
    body = ue.body_of(resp)
    answers = body.get("personalisation", {})
    return {
        "new": sum(int(w.get("newAccounts", 0)) for w in body["weeks"]),
        **{key: int(answers.get(key, 0)) for key in ("accepted", "refused", "noAnswer")},
    }


@given("the admin has read the account numbers")
def read_before(world: World) -> None:
    world.state.extra["before"] = _numbers(world)


@when("three buyers sign up, one accepts personalisation, one refuses and one does nothing")
def three_buyers(world: World) -> None:
    for granted in (True, False, None):
        user = ue.register_buyer(world)
        if granted is None:
            continue
        record = {
            "purpose": PERSONALIZATION,
            "granted": granted,
            "version": "1",
            "source": "banner",
        }
        resp = ue.call(RECORD_CONSENT, {"records": [record]}, user["token"])
        assert resp.status_code == httpx.codes.OK, f"RecordConsent: {resp.text[:300]}"


@then("the new accounts rise by at least 3 and each of the three answers by at least 1")
def numbers_rose(world: World) -> None:
    before, after = world.state.extra["before"], _numbers(world)
    rise = {key: after[key] - before[key] for key in after}
    assert rise["new"] >= 3, rise
    assert all(rise[key] >= 1 for key in ("accepted", "refused", "noAnswer")), rise


@then("the cockpit shows the account panel")
def panel_shown(world: World) -> None:
    sign_in_admin_app(world, ue.admin_token(world))
    page = CockpitPage(world.page)
    page.navigate()
    expect(page.account_panel).to_contain_text("Tài khoản mới", timeout=timeouts.NAVIGATION)
