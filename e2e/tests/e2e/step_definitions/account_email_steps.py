"""Account email: registration, mailed link, erasure and the browser journey (change account-email)."""

from __future__ import annotations

import time

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.constants import PageName, timeouts
from src.pages import RegisterPage, VerifyEmailPage
from src.pages.account_security_page import AccountSecurityPage
from src.utils import data as fake
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import account_email_support as ae
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

ERASURE_WAIT_S = 45.0


def _x(world: World) -> dict:
    return world.state.extra


# ── gateway ──────────────────────────────────────────────────────────────────
@given("a visitor registers through the gateway with an email address")
def registers_with_email(world: World) -> None:
    _x(world)["since"] = time.time() - 1
    email = ae.unique_email()
    user = ae.register_with_email(email)
    _x(world).update(user=user, emails=[email])
    shown = ae.account(user["token"])
    assert shown.get("pendingEmail") == email, f"the address is not pending: {sorted(shown)}"
    assert not shown.get("emailVerified") and not shown.get("email"), "confirmed without a link"


@given("the token of the mailed link is sent to ConfirmEmail without a session")
@when("the token of the mailed link is sent to ConfirmEmail without a session")
def confirms_link(world: World) -> None:
    token = ae.link_token(_x(world)["user"]["email"])
    _x(world)["link_token"] = token
    resp = ae.confirm(token)
    assert resp.status_code == 200, f"ConfirmEmail: {resp.status_code} {resp.text[:300]}"


@then("GetMyAccount shows the address as confirmed and none as pending")
def account_confirmed(world: World) -> None:
    user = _x(world)["user"]
    shown = ae.account(user["token"])
    assert shown.get("email") == user["email"] and shown.get("emailVerified") is True, sorted(shown)
    assert not shown.get("pendingEmail"), "an address is still pending"


@then("the same token is refused the second time")
def token_is_single_use(world: World) -> None:
    resp = ae.confirm(_x(world)["link_token"])
    assert resp.status_code == 400, f"{resp.status_code} {resp.text[:200]}"
    assert ue.code_of(resp) == "invalid_argument"


@then("the logs of identity and notification hold neither the address nor the token")
def logs_hold_nothing(world: World) -> None:
    for service, text in ae.service_logs(_x(world)["since"]).items():
        assert _x(world)["user"]["email"] not in text, f"the {service} log holds the address"
        assert _x(world)["link_token"] not in text, f"the {service} log holds the link token"


# ── erasure ──────────────────────────────────────────────────────────────────
@given("the user asks for another address that stays pending")
def second_address(world: World) -> None:
    email = ae.unique_email("mail2")
    ae.set_email_after_cap(_x(world)["user"], email)
    ae.link_token(email)
    _x(world)["emails"].append(email)


@when("the user requests account deletion and the window passes")
def deletion_passes(world: World) -> None:
    user = _x(world)["user"]
    held = {email: ae.databases_holding(email) for email in _x(world)["emails"]}
    assert all(sorted(dbs) == sorted(ae.DATABASES) for dbs in held.values()), "setup: not stored"
    resp = ad.request_deletion(user["token"], user["password"])
    assert resp.status_code == 200, f"request failed: {resp.status_code} {resp.text[:300]}"
    bound = ad.OVERRIDE_WINDOW_S + 2 * ad.OVERRIDE_SWEEP_S + 15
    erased = ue.wait_until(lambda: ad.user_row(user["id"])["status"] == "deleted", bound)
    assert erased, f"the account was not erased within {bound:.0f}s"


@then("neither address is found in identity_db or notification_db")
def addresses_are_gone(world: World) -> None:
    emails = _x(world)["emails"]
    gone = ue.wait_until(lambda: not any(ae.databases_holding(e) for e in emails), ERASURE_WAIT_S)
    assert gone, f"an address is still stored in {[ae.databases_holding(e) for e in emails]}"


@then("no mail row of the user is left in either database")
def no_mail_rows(world: World) -> None:
    assert ae.mail_rows(_x(world)["user"]["id"]) == 0


# ── browser ──────────────────────────────────────────────────────────────────
@when("the visitor signs up with an email address")
def signs_up(world: World) -> None:
    username = fake.unique_username("mailui")
    _x(world)["ui_email"] = f"{username}@example.com"
    page: RegisterPage = world.get_page(PageName.REGISTER)  # type: ignore[assignment]
    page.register(username, world.settings.seed_password, email=_x(world)["ui_email"])
    expect(world.page).not_to_have_url(page.url(), timeout=timeouts.NAVIGATION)


@when("the visitor opens the mailed link")
def opens_link(world: World) -> None:
    token = ae.link_token(_x(world)["ui_email"])
    _x(world)["link_token"] = token
    page: VerifyEmailPage = world.get_page(PageName.VERIFY_EMAIL)  # type: ignore[assignment]
    page.open_link(token)
    expect(page.confirm_button).to_be_visible()


@then("the address bar holds no token")
def no_token_in_address_bar(world: World) -> None:
    page: VerifyEmailPage = world.get_page(PageName.VERIFY_EMAIL)  # type: ignore[assignment]
    expect(world.page).to_have_url(page.url())


@when("the visitor presses the confirm button")
def presses_confirm(world: World) -> None:
    page: VerifyEmailPage = world.get_page(PageName.VERIFY_EMAIL)  # type: ignore[assignment]
    page.confirm()


@then("the page reports that the address is confirmed")
def reports_success(world: World) -> None:
    page: VerifyEmailPage = world.get_page(PageName.VERIFY_EMAIL)  # type: ignore[assignment]
    expect(page.success_message).to_be_visible()


@then("the account security page shows the address as confirmed")
def security_shows_confirmed(world: World) -> None:
    page = AccountSecurityPage(world.page)
    page.navigate()
    expect(page.confirmed_email(_x(world)["ui_email"])).to_be_visible()
