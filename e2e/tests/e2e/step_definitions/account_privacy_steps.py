"""Steps for frontend/account_privacy_ui.feature (change frontend-account-privacy).

Black box: the browser drives /account/privacy; state is read back through the gateway
(PrivacyService.ListMyConsents / GetAccountDeletionStatus) and "calls the gateway received" from the
gateway log. Accounts are seeded through real RPCs.
"""

from __future__ import annotations

import time
from urllib.parse import unquote

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages.privacy_page import PrivacyPage
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.frontend_legal_steps import ANALYTICS, MARKETING
from tests.e2e.step_definitions.legal_consent_steps import _all_records
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import data_export_support as de
from tests.e2e.support import legal_ui_support as lu
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

CONSENT_COOKIE = "agora_consent"
PRIVACY_PATH = "/account/privacy"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("priv", {})


def _page(world: World) -> PrivacyPage:
    return PrivacyPage(world.page)


def _base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def _user(world: World) -> dict:
    return _x(world)["user"]


def _sign_in(world: World, user: dict, cookie: str | None = None) -> None:
    world.context.add_cookies(session_cookies(world.settings, user["token"]))
    if cookie is not None:
        world.context.add_cookies(
            [
                {
                    "name": CONSENT_COOKIE,
                    "value": f"v=1&{cookie}&ts={int(time.time())}",
                    "url": _base(world),
                }
            ]
        )
    _x(world)["user"] = user
    _x(world)["baseline"] = len(_all_records(user["token"]))


def _consent_cookie(world: World) -> str:
    for c in world.context.cookies(_base(world)):
        if c["name"] == CONSENT_COOKIE:
            return unquote(c["value"])
    return ""


def _calls(procedure: str, since: str) -> int:
    lu.settle_gateway_log()
    return lu.gateway_calls(procedure, since)


def _record(user: dict, purpose: str, granted: bool) -> None:
    resp = ue.call(
        de.RECORD_CONSENT,
        {"records": [{"purpose": purpose, "granted": granted, "version": "1", "source": "banner"}]},
        user["token"],
    )
    assert resp.status_code == 200, f"RecordConsent {resp.status_code}: {resp.text[:300]}"


# ── givens ───────────────────────────────────────────────────────────────────


@given(
    parsers.parse(
        'a signed-in privacy buyer with analytics granted and the consent cookie "{value}"'
    )
)
def buyer_analytics_granted(world: World, value: str) -> None:
    user = ue.register_user("buyer", "priv")
    _record(user, ANALYTICS, True)
    _sign_in(world, user, cookie=value)


@given("the privacy stack runs the default 48 hour cancel window")
def default_window(world: World) -> None:
    window = ad.configured_window_s()
    assert window in (None, ad.DEFAULT_WINDOW_S), (
        f"identity runs with ACCOUNT_DELETION_CANCEL_WINDOW={window}s; "
        "use the default stack for this scenario"
    )


@given("a signed-in privacy buyer with no obligations")
def buyer_no_obligations(world: World) -> None:
    _sign_in(world, ue.register_user("buyer", "priv_del"))


# ── navigation ───────────────────────────────────────────────────────────────


@when("the buyer opens the privacy page")
def open_page(world: World) -> None:
    _page(world).open(PRIVACY_PATH)
    expect(_page(world).heading).to_be_visible(timeout=timeouts.NAVIGATION)


# ── consent ──────────────────────────────────────────────────────────────────


@when(parsers.parse('the buyer switches "{off}" off and "{on}" on and saves'))
def switch_and_save(world: World, off: str, on: str) -> None:
    page = _page(world)
    page.toggle(off).uncheck()
    page.toggle(on).check()
    _x(world)["since"] = lu.mark()
    page.save_button.click()


@then(parsers.parse('the toast "{text}" is shown'))
def toast(world: World, text: str) -> None:
    expect(world.page.get_by_text(text)).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse('the privacy consent cookie holds "{fragment}"'))
def cookie_holds(world: World, fragment: str) -> None:
    deadline = time.monotonic() + 10
    while fragment not in _consent_cookie(world) and time.monotonic() < deadline:
        time.sleep(0.25)
    assert fragment in _consent_cookie(world), _consent_cookie(world)


@then(parsers.parse("the gateway received {n:d} RecordConsent call from the privacy buyer"))
def record_calls(world: World, n: int) -> None:
    assert _calls(lu.RECORD_PROC, _x(world)["since"]) == n


@then(
    parsers.parse(
        "the ledger gained exactly 2 account rows for ANALYTICS withdrawn and MARKETING granted "
        'at version "{version}"'
    )
)
def ledger_two_rows(world: World, version: str) -> None:
    deadline = time.monotonic() + 15
    new: list[dict] = []
    while time.monotonic() < deadline:
        rows = _all_records(_user(world)["token"])
        new = rows[: len(rows) - _x(world)["baseline"]]
        if len(new) >= 2:
            break
        time.sleep(0.5)
    assert len(new) == 2, new
    by = {r["purpose"]: r for r in new}
    assert set(by) == {ANALYTICS, MARKETING}, new
    assert not by[ANALYTICS].get("granted") and by[MARKETING].get("granted") is True, new
    assert all(r["source"] == "account" and r["version"] == version for r in new), new


@then("the consent history shows the 2 new records")
def history_gained(world: World) -> None:
    expect(_page(world).history_rows).to_have_count(
        _x(world)["baseline"] + 2, timeout=timeouts.NAVIGATION
    )


# ── deletion ─────────────────────────────────────────────────────────────────
def _confirm_deletion(world: World, password: str) -> None:
    page = _page(world)
    page.delete_offer.click()
    expect(page.dialog).to_be_visible(timeout=timeouts.NAVIGATION)
    page.password_field.fill(password)
    _x(world)["before"] = time.time()
    page.dialog_confirm.click()


@when("the buyer opens the deletion dialog and confirms with the correct password")
def confirm_correct(world: World) -> None:
    _confirm_deletion(world, _user(world)["password"])
    _x(world)["after"] = time.time()


@then(parsers.parse('the pending deletion panel shows with the "{label}" button'))
def pending_panel(world: World, label: str) -> None:
    expect(world.page.get_by_role("button", name=label)).to_be_visible(timeout=timeouts.NAVIGATION)
    _x(world)["after"] = time.time()


@then("the stored erase time is the deletion window after the request within 5 seconds")
def erase_time(world: World) -> None:
    erase = ad.erase_after_of(ad.status_body(_user(world)["token"]))
    assert erase is not None, "no erase_after stored"
    x = _x(world)
    low = x["before"] + ad.DEFAULT_WINDOW_S - ad.TIMESTAMP_SKEW_S
    high = x["after"] + ad.DEFAULT_WINDOW_S + ad.TIMESTAMP_SKEW_S
    assert low <= erase <= high, (erase - x["before"], ad.DEFAULT_WINDOW_S)
