"""Steps for frontend/user_enforcement_ui.feature (frontend-user-enforcement, initiative q6-trust-enforcement).

Fresh accounts per scenario (never a shared seeded user): registered through the gateway
(user_enforcement_support, owned by identity-user-enforcement, imported only). Every assertion is
on the rendered page, plus the stored status read back through the gateway.
"""

from __future__ import annotations

import re
from datetime import datetime, timedelta, timezone

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages.admin_users_page import AdminUsersPage
from src.pages.login_page import LoginPage
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

REFUSAL = "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ."
SUCCESS = re.compile(r"Đã cập nhật trạng thái; đã đăng xuất \d+ phiên\.")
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


@given(parsers.parse('an admin has set that {who} to "{status}"'))
def admin_sets(world: World, who: str, status: str) -> None:
    user = _x(world)[who]
    resp = ue.set_user_status(
        world,
        user["id"],
        status,
        reason="abuse",
        until=ue.in_future(3600) if status == "suspended" else None,
    )
    assert (
        resp.status_code == 200
    ), f"setup SetUserStatus failed: {resp.status_code} {resp.text[:200]}"
    row = ue.stored_user(world, user["id"])
    assert row.get("status") == f"USER_STATUS_{status.upper()}", row


# ── Whens ────────────────────────────────────────────────────────────────
@when("the visitor opens the users page")
@when("the admin opens the users page")
def open_users(world: World) -> None:
    world.page.goto(f"{world.settings.admin_base_url}/admin/users", wait_until="domcontentloaded")


@when("the admin searches for that buyer's username")
def search_buyer(world: World) -> None:
    _users(world).search(_x(world)["buyer"]["username"])
    world.page.wait_for_url(re.compile(r"query="), timeout=timeouts.NAVIGATION)


@when(
    parsers.parse(
        'the admin submits "{status}" with reason "{reason}" and an end time one hour ahead'
    )
)
def submit_with_until(world: World, status: str, reason: str) -> None:
    until = (datetime.now(VN) + timedelta(hours=1)).replace(second=0, microsecond=0)
    _x(world)["until_text"] = until.strftime("%Y-%m-%d %H:%M")
    _users(world).submit_status(
        _x(world)["buyer"]["username"], status, reason, until.strftime("%Y-%m-%dT%H:%M")
    )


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


@then(parsers.parse('the table shows that buyer with status "{label}"'))
def buyer_listed(world: World, label: str) -> None:
    row = _users(world).row_of(_x(world)["buyer"]["username"])
    expect(row).to_have_count(1, timeout=timeouts.NAVIGATION)
    expect(_status_cell(row)).to_have_text(label, timeout=timeouts.NAVIGATION)
    expect(row).to_contain_text(_x(world)["buyer"]["id"])


@then("the users page shows the success message")
def success_message(world: World) -> None:
    expect(_users(world).flash).to_contain_text(SUCCESS, timeout=timeouts.NAVIGATION)


@then(parsers.parse('the buyer\'s row reads "{label}" with that end time'))
def row_reads_with_until(world: World, label: str) -> None:
    row = _users(world).row_of(_x(world)["buyer"]["username"])
    expect(_status_cell(row)).to_have_text(label, timeout=timeouts.NAVIGATION)
    expect(row).to_contain_text(_x(world)["until_text"], timeout=timeouts.NAVIGATION)


@then(parsers.parse('the buyer\'s row reads "{label}"'))
def row_reads(world: World, label: str) -> None:
    row = _users(world).row_of(_x(world)["buyer"]["username"])
    expect(_status_cell(row)).to_have_text(label, timeout=timeouts.NAVIGATION)


@then(parsers.parse('the gateway reports the buyer as "{status}"'))
def gateway_status(world: World, status: str) -> None:
    row = ue.stored_user(world, _x(world)["buyer"]["id"])
    assert row.get("status") == f"USER_STATUS_{status.upper()}", row


@then("the login page shows the fixed refusal text")
def shows_refusal(world: World) -> None:
    expect(world.page.get_by_text(REFUSAL)).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the browser is still on the login page")
def still_login(world: World) -> None:
    assert "/login" in world.page.url, world.page.url


@then("the browser leaves the login page")
def left_login(world: World) -> None:
    world.page.wait_for_url(lambda u: "/login" not in u, timeout=timeouts.NAVIGATION)


@then("the header shows the signed-in state")
def header_signed_in(world: World) -> None:
    expect(world.page.get_by_role("button", name="Đăng xuất")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
