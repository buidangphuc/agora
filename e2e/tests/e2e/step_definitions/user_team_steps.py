"""Steps for admin/user_team.feature (change kyc-user-rights)."""

from __future__ import annotations

from datetime import datetime, timedelta

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.constants import timeouts
from src.pages.admin_users_page import AdminUsersPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

SUSPENDED = "USER_STATUS_SUSPENDED"


def _search_seller(world: World, token: str) -> AdminUsersPage:
    world.context.clear_cookies()
    sign_in_admin_app(world, token)
    world.page.goto(admin_url(world, "/admin/users"), wait_until="domcontentloaded")
    users = AdminUsersPage(world.page)
    seller_id = st.bag(world)["seller"]["id"]
    users.search(seller_id)
    expect(users.row_of(seller_id)).to_have_count(1, timeout=timeouts.NAVIGATION)
    return users


@given("a seller to suspend")
def seller(world: World) -> None:
    st.bag(world)["seller"] = ue.register_user("seller", "ut_seller")


@given("a user team member and a member with user.view only created through the gateway")
def members(world: World) -> None:
    owner = aud.admin_token(world)
    st.bag(world).update(
        enforcer=st.create_member_through_gateway(owner, ["user.view", "user.set_status"]),
        reader=st.create_member_through_gateway(owner, ["user.view"]),
    )


@when("the user team member suspends the seller on the users page")
def suspend(world: World) -> None:
    b = st.bag(world)
    users = _search_seller(world, b["enforcer"]["token"])
    until = (datetime.now() + timedelta(days=3)).strftime("%Y-%m-%dT%H:%M")
    users.submit_status(b["seller"]["id"], "Tạm khóa", "fraud", until)


@then("the seller is suspended")
def suspended(world: World) -> None:
    seller_id = st.bag(world)["seller"]["id"]
    assert ue.wait_until(
        lambda: ue.stored_user(world, seller_id).get("status") == SUSPENDED, 20
    ), ue.stored_user(world, seller_id)


@then("the audit log names the user team member for the suspension")
def audited(world: World) -> None:
    b = st.bag(world)
    found = aud.events_for(world, "user", b["seller"]["id"], action="user.set_status")
    assert [e.get("actorId") for e in found] == [b["enforcer"]["user_id"]], found


@then("the member with user.view only sees the seller without the status form")
def read_only(world: World) -> None:
    b = st.bag(world)
    users = _search_seller(world, b["reader"]["token"])
    expect(users.status_form_of(b["seller"]["id"])).to_have_count(0)


@then("the SetUserStatus call with that member's token answers HTTP 403")
def call_refused(world: World) -> None:
    b = st.bag(world)
    resp = ue.set_user_status(world, b["seller"]["id"], "active", token=b["reader"]["token"])
    assert resp.status_code == 403, f"{resp.status_code} {resp.text[:300]}"
