"""Steps for admin/staff_management.feature (change staff-management)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.admin_staff_detail_page import AdminStaffDetailPage
from src.pages.admin_staff_group_page import AdminStaffGroupPage
from src.pages.admin_vouchers_page import AdminVouchersPage
from src.pages.login_page import LoginPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.support import admin_eval_ui_support as ui
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import audit_support as aud
from tests.e2e.support import staff_support as st
from tests.e2e.support.world import World

CONTROL = re.compile(r"Tạo voucher|Ngừng|Xoá|Xóa|Lưu|Sửa")


@given("a voucher exists")
def voucher_exists(world: World) -> None:
    code = av.fresh_code("STAFF")
    av.create_voucher(aud.admin_token(world), code)
    st.bag(world)["code"] = code


@when(parsers.parse('the owner unticks "{label}" on the page of the group'))
def untick_permission(world: World, label: str) -> None:
    page = AdminStaffGroupPage(world.page)
    goto_streamed(world.page, admin_url(world, f"/admin/staff/groups/{st.bag(world)['group_id']}"))
    page.remove_permission(label)
    expect(page.dialog).to_have_count(0, timeout=timeouts.NAVIGATION)


@then("the member signs in again and sees the vouchers without a control")
def member_sees_no_control(world: World) -> None:
    b = st.bag(world)
    token = ui.login_result(b["identifier"], b["password"])["token"]
    world.context.clear_cookies()
    sign_in_admin_app(world, token)
    page = AdminVouchersPage(world.page)
    page.navigate()
    assert page.find_row(b["code"]) is not None, f"voucher {b['code']} is not listed"
    expect(world.page.get_by_role("link", name=CONTROL)).to_have_count(0)
    expect(world.page.get_by_role("table").get_by_role("button")).to_have_count(0)


@when("the owner ends the employment on the page of the person")
def end_employment(world: World) -> None:
    page = AdminStaffDetailPage(world.page)
    goto_streamed(world.page, admin_url(world, f"/admin/staff/{st.bag(world)['user_id']}"))
    page.end_employment()
    expect(page.dialog).to_have_count(0, timeout=timeouts.NAVIGATION)


@then("the member cannot sign in")
def member_cannot_sign_in(world: World) -> None:
    b = st.bag(world)
    resp = ui.login(b["identifier"], b["password"])
    assert resp.status_code >= 400, f"signed in after the end: {resp.status_code}"


@when("the owner gives a new one-time password on the page of the person")
def new_one_time_password(world: World) -> None:
    page = AdminStaffDetailPage(world.page)
    goto_streamed(world.page, admin_url(world, f"/admin/staff/{st.bag(world)['user_id']}"))
    page.reset_password()


@then("the page shows the password once")
def shows_password_once(world: World) -> None:
    page = AdminStaffDetailPage(world.page)
    expect(page.one_time_password).to_be_visible(timeout=timeouts.NAVIGATION)
    st.bag(world)["one_time"] = page.one_time_password.inner_text().strip()
    goto_streamed(world.page, world.page.url)
    expect(page.one_time_password).to_have_count(0)


@then("the member signs in with the new one-time password and must change it")
def signs_in_with_new_password(world: World) -> None:
    b = st.bag(world)
    world.context.clear_cookies()
    goto_streamed(world.page, admin_url(world, "/login"))
    LoginPage(world.page).login(b["identifier"], b["one_time"])
    world.page.wait_for_url("**/change-password**", timeout=timeouts.NAVIGATION)
