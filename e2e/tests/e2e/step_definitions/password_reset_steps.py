"""Password reset by mail: the browser journey and the answer to a stranger (change password-reset-by-email)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.constants import PageName, timeouts
from src.pages import ForgotPasswordPage, LoginPage, ResetPasswordPage
from src.utils import data as fake
from tests.e2e.flows import wait_until_rejected
from tests.e2e.support import account_email_support as ae
from tests.e2e.support import handoff_support as hs
from tests.e2e.support import password_reset_support as pr
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra


@given("a buyer with a confirmed email address")
def buyer_with_confirmed_email(world: World) -> None:
    _x(world)["user"] = pr.buyer_with_confirmed_email()


# ── gateway ──────────────────────────────────────────────────────────────────
@given("another buyer whose address is not confirmed")
def buyer_with_pending_email(world: World) -> None:
    _x(world)["pending_user"] = ae.register_with_email(ae.unique_email("pending"))


@when("a visitor asks for a password reset for an unknown username and for both buyers")
def asks_for_resets(world: World) -> None:
    names = [
        fake.unique_username("nobody"),
        _x(world)["pending_user"]["username"],
        _x(world)["user"]["username"],
    ]
    _x(world)["answers"] = [pr.request_reset(name) for name in names]


@then("the three answers are identical")
def answers_are_identical(world: World) -> None:
    answers = {(r.status_code, r.content) for r in _x(world)["answers"]}
    assert len(answers) == 1, f"the answers differ: {answers}"
    assert _x(world)["answers"][0].status_code == 200, answers


@then("only the buyer with the confirmed address gets a reset mail")
def only_confirmed_gets_mail(world: World) -> None:
    pr.reset_token(_x(world)["user"]["id"])
    assert pr.reset_mail_count(_x(world)["pending_user"]["id"]) == 0


# ── browser ──────────────────────────────────────────────────────────────────
@given("the buyer has two sessions and an unused hand-off code")
def two_sessions_and_code(world: World) -> None:
    user = _x(world)["user"]
    first, second = ue.login(user), ue.login(user)
    _x(world).update(sessions=[first, second], handoff=pr.handoff_code(first["token"]))


@when("the buyer asks for a reset link in the browser")
def asks_in_browser(world: World) -> None:
    login: LoginPage = world.get_page(PageName.LOGIN)  # type: ignore[assignment]
    login.navigate()
    login.forgot_password_link.click()
    page: ForgotPasswordPage = world.get_page(PageName.FORGOT_PASSWORD)  # type: ignore[assignment]
    expect(world.page).to_have_url(page.url(), timeout=timeouts.NAVIGATION)
    page.request_link(_x(world)["user"]["username"])
    expect(page.confirmation).to_be_visible()


@when("the buyer opens the mailed reset link")
def opens_reset_link(world: World) -> None:
    token = pr.reset_token(_x(world)["user"]["id"])
    _x(world)["reset_token"] = token
    page: ResetPasswordPage = world.get_page(PageName.RESET_PASSWORD)  # type: ignore[assignment]
    page.open_link(token)
    expect(page.password_input).to_be_visible()


@then("the address bar of the reset page holds no token")
def no_token_in_address_bar(world: World) -> None:
    page: ResetPasswordPage = world.get_page(PageName.RESET_PASSWORD)  # type: ignore[assignment]
    expect(world.page).to_have_url(page.url())


@when("the buyer sets a new password")
def sets_new_password(world: World) -> None:
    _x(world)["new_password"] = f"{_x(world)['user']['password']}-new"
    page: ResetPasswordPage = world.get_page(PageName.RESET_PASSWORD)  # type: ignore[assignment]
    page.set_password(_x(world)["new_password"])


@then("the login page is open without a session")
def login_page_without_session(world: World) -> None:
    login: LoginPage = world.get_page(PageName.LOGIN)  # type: ignore[assignment]
    expect(login.identifier_input).to_be_visible(timeout=timeouts.NAVIGATION)
    names = {c["name"] for c in world.context.cookies()}
    assert "session" not in names, "the reset signed the buyer in"


@then("both sessions are refused at refresh and at the gateway")
def sessions_are_refused(world: World) -> None:
    for session in _x(world)["sessions"]:
        refreshed = hs.refresh(session["refresh"])
        assert refreshed.code == "unauthenticated", refreshed.failure
        wait_until_rejected(session["token"], float(ue.REVOKE_WITHIN_S))


@then("the hand-off code is refused")
def handoff_is_refused(world: World) -> None:
    redeemed = hs.redeem(_x(world)["handoff"])
    assert not redeemed.ok, "a hand-off code of an ended session was redeemed"


@then("the old password is refused and the new one signs in")
def only_new_password_works(world: World) -> None:
    user = _x(world)["user"]
    old = ue.login_raw(user["username"], user["password"])
    assert ue.code_of(old) == "unauthenticated", f"{old.status_code} {old.text[:200]}"
    ue.login(user, _x(world)["new_password"])


@then("the reset link is refused the second time")
def reset_link_is_single_use(world: World) -> None:
    resp = pr.reset_password(_x(world)["reset_token"], "another-password")
    assert ue.code_of(resp) == "invalid_argument", f"{resp.status_code} {resp.text[:200]}"
