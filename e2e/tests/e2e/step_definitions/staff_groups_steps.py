"""Steps for admin/staff_groups.feature (change staff-groups-voucher-team)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.admin_staff_groups_page import AdminStaffGroupsPage
from src.pages.admin_staff_page import AdminStaffPage
from src.pages.admin_vouchers_page import END_LABEL, AdminVouchersPage
from src.pages.change_password_page import ChangePasswordPage
from src.pages.login_page import LoginPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import audit_support as aud
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

REVOKED_WITHIN_S = 10


@given("the owner is signed in the admin app")
def owner_signed_in(world: World) -> None:
    owner = aud.admin_token(world)
    st.bag(world)["owner"] = owner
    sign_in_admin_app(world, owner)


@given("a voucher team member created through the gateway")
def voucher_member(world: World) -> None:
    b = st.bag(world)
    b["owner"] = aud.admin_token(world)
    b.update(st.create_member_through_gateway(b["owner"]))


@given("the member's token is accepted")
def token_accepted(world: World) -> None:
    st.ok(ue.call(st.LIST_VOUCHERS, {}, st.bag(world)["token"]))


@when("the owner creates a voucher group and a member on the screens")
def create_on_screens(world: World) -> None:
    b = st.bag(world)
    b["group_name"] = st.unique_group_name()
    b["identifier"] = st.unique_email()
    groups = AdminStaffGroupsPage(world.page)
    groups.navigate()
    groups.create(b["group_name"], st.EDIT_LABEL)
    expect(groups.row_of(b["group_name"])).to_be_visible(timeout=timeouts.NAVIGATION)
    staff = AdminStaffPage(world.page)
    staff.navigate()
    staff.create(b["identifier"], "Nhân viên e2e", b["group_name"])
    expect(staff.one_time_password).to_be_visible(timeout=timeouts.NAVIGATION)
    b["one_time"] = staff.one_time_password.inner_text().strip()


@when("the member signs in with the one-time password and sets a new one")
def member_signs_in(world: World) -> None:
    b = st.bag(world)
    world.context.clear_cookies()
    goto_streamed(world.page, admin_url(world, "/login"))
    LoginPage(world.page).login(b["identifier"], b["one_time"])
    world.page.wait_for_url("**/change-password**", timeout=timeouts.NAVIGATION)
    ChangePasswordPage(world.page).change(b["one_time"], st.new_password())


@then("the member lands on the vouchers")
def lands_on_vouchers(world: World) -> None:
    world.page.wait_for_url("**/admin/vouchers", timeout=timeouts.NAVIGATION)


@then(parsers.parse('the menu holds only "{label}"'))
def menu_holds_only(world: World, label: str) -> None:
    links = world.page.get_by_role("navigation", name="Quản trị").get_by_role("link")
    expect(links).to_have_text([label], timeout=timeouts.NAVIGATION)


@then("the member creates a voucher and stops it")
def create_and_stop(world: World) -> None:
    page = AdminVouchersPage(world.page)
    code = av.fresh_code("STAFF")
    goto_streamed(world.page, admin_url(world, "/admin/vouchers/new"))
    page.wait_until_interactive(world.page.get_by_role("button", name="Xem lại trước khi tạo"))
    page.field("mã voucher").first.fill(code)
    page.field("phần trăm giảm").fill("10")
    page.fill_date("bắt đầu", av.iso(days=1))
    page.fill_date(END_LABEL, av.iso(days=30))
    page.submit_form()
    expect(world.page.get_by_test_id("voucher-created")).to_be_visible(timeout=timeouts.NAVIGATION)
    page.navigate()
    row = page.find_row(code)
    assert row is not None, f"voucher {code} is not listed"
    page.press(row, re.compile(r"^ngừng voucher$", re.I))
    page.press(page.dialog.first, re.compile(r"^xác nhận", re.I))
    expect(page.dialog).to_have_count(0, timeout=timeouts.NAVIGATION)
    expect(page.find_row(code)).to_contain_text(re.compile("đã ngừng|stopped", re.I))


@when("the member opens the admin app")
def member_opens_app(world: World) -> None:
    sign_in_admin_app(world, st.bag(world)["token"])


@then(parsers.parse('the pages "{first}" and "{second}" say "{message}"'))
def pages_refuse(world: World, first: str, second: str, message: str) -> None:
    for path in (first, second):
        goto_streamed(world.page, admin_url(world, path))
        expect(world.page.get_by_text(message).first).to_be_visible(timeout=timeouts.NAVIGATION)


@then(
    "the calls ListUsers, ListCampaigns and ResolvePayout with the member's token answer HTTP 403"
)
def calls_refused(world: World) -> None:
    token = st.bag(world)["token"]
    calls = {
        ue.LIST_USERS: {},
        st.LIST_CAMPAIGNS: {},
        st.RESOLVE_PAYOUT: {"payoutId": "none", "outcome": "PAYOUT_OUTCOME_APPROVED"},
    }
    for path, body in calls.items():
        resp = ue.call(path, body, token)
        assert resp.status_code == 403, f"{path}: {resp.status_code} {resp.text[:300]}"


@when("the owner takes the group away")
def take_group_away(world: World) -> None:
    b = st.bag(world)
    st.ok(st.post("SetStaffGroups", {"userId": b["user_id"], "groupIds": []}, b["owner"]))


@then(parsers.parse("within {seconds:d} seconds the member's old token answers HTTP 401"))
def old_token_rejected(world: World, seconds: int) -> None:
    token = st.bag(world)["token"]
    assert ue.wait_until(
        lambda: ue.call(st.LIST_VOUCHERS, {}, token).status_code == 401,
        min(seconds, REVOKED_WITHIN_S),
        0.5,
    ), f"the old token was still accepted after {seconds}s"


@then("the audit log has the grant and the removal")
def audit_has_both(world: World) -> None:
    b = st.bag(world)
    actor = ue.user_id_of(b["owner"])
    for target_type, target_id, action in (
        ("staff_group", b["group_id"], "staff_group.create"),
        ("user", b["user_id"], "staff.create"),
        ("user", b["user_id"], "staff.set_groups"),
    ):
        aud.assert_one_event(
            world, target_type=target_type, target_id=target_id, action=action, actor_id=actor
        )
