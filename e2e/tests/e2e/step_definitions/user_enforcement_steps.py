"""Steps for frontend/user_enforcement_ui.feature (frontend-user-enforcement, initiative q6-trust-enforcement).

Fresh accounts per scenario (never a shared seeded user): registered through the gateway
(user_enforcement_support, owned by identity-user-enforcement, imported only). Every assertion is
on the rendered page, plus the stored status read back through the gateway.
"""

from __future__ import annotations

import re
from datetime import timedelta, timezone

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages.admin_users_page import AdminUsersPage
from src.pages.login_page import LoginPage
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

REFUSAL = "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ."
VN = timezone(timedelta(hours=7))


def _x(world: World) -> dict:
    return world.state.extra.setdefault("ueui", {})


def _users(world: World) -> AdminUsersPage:
    return AdminUsersPage(world.page)


def _login(world: World) -> LoginPage:
    return LoginPage(world.page)


def _status_cell(row):
    """The 'Trạng thái' td (4th column). The row also embeds the status <select> whose options list
    every label, so whole-row text matching would pass before the update lands."""
    return row.locator("td").nth(3)


def _subject(world: World) -> dict:
    x = _x(world)
    return x.get("buyer") or x["seller"]


# ── Givens ───────────────────────────────────────────────────────────────
@given("a freshly registered buyer for the users page")
def fresh_buyer(world: World) -> None:
    _x(world)["buyer"] = ue.register_user("buyer", "ueui_buyer")


# ── Whens ────────────────────────────────────────────────────────────────
@when("the visitor opens the users page")
@when("the admin opens the users page")
def open_users(world: World) -> None:
    world.page.goto(f"{world.settings.admin_base_url}/admin/users", wait_until="domcontentloaded")


@when("the admin searches for that buyer's username")
def search_buyer(world: World) -> None:
    _users(world).search(_x(world)["buyer"]["username"])
    world.page.wait_for_url(re.compile(r"query="), timeout=timeouts.NAVIGATION)


@when(parsers.parse('the admin submits "{status}" with reason "{reason}" and no end time'))
def submit_no_until(world: World, status: str, reason: str) -> None:
    _users(world).submit_status(_x(world)["buyer"]["username"], status, reason)


def _browser_login(world: World, password: str, host: str | None = None) -> None:
    user = _subject(world)
    world.context.clear_cookies()
    page = _login(world)
    if host:
        page.goto(f"{host.rstrip('/')}/login")
    else:
        page.navigate()
    page.login(user["username"], password)


@when("the buyer submits the correct password on the login page")
def login_correct(world: World) -> None:
    _browser_login(world, _x(world)["buyer"]["password"])


# ── Thens ────────────────────────────────────────────────────────────────


@then(parsers.parse('the buyer\'s row reads "{label}"'))
def row_reads(world: World, label: str) -> None:
    row = _users(world).row_of(_x(world)["buyer"]["username"])
    expect(_status_cell(row)).to_have_text(label, timeout=timeouts.NAVIGATION)


@then(parsers.parse('the gateway reports the buyer as "{status}"'))
def gateway_status(world: World, status: str) -> None:
    row = ue.stored_user(world, _x(world)["buyer"]["id"])
    assert row.get("status") == f"USER_STATUS_{status.upper()}", row


@then("the browser leaves the login page")
def left_login(world: World) -> None:
    world.page.wait_for_url(lambda u: "/login" not in u, timeout=timeouts.NAVIGATION)


@then("the header shows the signed-in state")
def header_signed_in(world: World) -> None:
    expect(world.page.get_by_role("button", name="Đăng xuất")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
