"""Steps for admin/customer_care_team.feature (change customer-care-rights)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.step_definitions.dispute_cases_steps import choose_ruling, detail_card
from tests.e2e.support import audit_support as aud
from tests.e2e.support import dde_support as d
from tests.e2e.support import dispute_cases_ui_support as ui
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.oic_order_support import Actor, OicWorld
from tests.e2e.support.world import World

LIST_DISPUTES = f"{d.ENGAGEMENT}/ListDisputes"
DISPUTES = "/admin/disputes"
ORDERS_PART = "Đơn đã mua"


def _bag(world: World) -> dict:
    return world.state.extra.setdefault("careteam", {})


def _care(world: World) -> OicWorld:
    return _bag(world).setdefault("orders", OicWorld())


def _heading(world: World, name: str):
    return world.page.get_by_role("heading", name=name, exact=True)


@given("a buyer with an open dispute created through the gateway")
def open_dispute(world: World) -> None:
    ui.seed(_care(world), "open")


@given(parsers.parse('a customer care member with "{permissions}"'))
def care_member(world: World, permissions: str) -> None:
    _bag(world)["member"] = st.create_member_through_gateway(
        aud.admin_token(world), permissions.split()
    )


@given("a voucher team member created through the gateway for the care check")
def voucher_member(world: World) -> None:
    _bag(world)["voucher"] = st.create_member_through_gateway(aud.admin_token(world))


@when("the care member opens the customer page of the buyer")
def open_customer(world: World) -> None:
    sign_in_admin_app(world, _bag(world)["member"]["token"])
    buyer = _care(world).actors["buyer"]
    goto_streamed(world.page, admin_url(world, f"/admin/customers/{buyer.user_id}"))
    expect(_heading(world, "Tài khoản")).to_be_visible(timeout=timeouts.NAVIGATION)


def _dispute_link(world: World):
    path = f"{DISPUTES}?dispute={_care(world).data['dispute_id']}"
    return world.page.locator(f'a[href="{path}"]')


@then("the customer page shows the account, the order and the dispute of the buyer")
def all_parts(world: World) -> None:
    w = _care(world)
    expect(world.page.get_by_text(w.actors["buyer"].user_id).first).to_be_visible()
    expect(_heading(world, ORDERS_PART)).to_be_visible()
    expect(world.page.locator(f'a[href="/admin/orders/{w.orders["order"]}"]')).to_be_visible()
    expect(_dispute_link(world)).to_be_visible()


@then("the customer page shows the account and the dispute of the buyer and no order part")
def no_order_part(world: World) -> None:
    w = _care(world)
    expect(world.page.get_by_text(w.actors["buyer"].user_id).first).to_be_visible()
    expect(_dispute_link(world)).to_be_visible()
    expect(_heading(world, ORDERS_PART)).to_have_count(0)
    expect(world.page.get_by_text(w.orders["order"])).to_have_count(0)


@when("the care member opens the dispute from the customer page")
def open_from_customer(world: World) -> None:
    _dispute_link(world).click()
    expect(detail_card(world.page).get_by_text("Đang chờ xử lý").first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@when("the care member rules for the seller")
def rule_for_seller(world: World) -> None:
    card = detail_card(world.page)
    card.get_by_role("button", name="Bắt đầu điều tra", exact=True).click()
    expect(card.get_by_role("button", name="Giải quyết", exact=True)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    choose_ruling(card, "Người bán thắng")
    card.get_by_role("button", name="Giải quyết", exact=True).click()
    dialog = card.page.get_by_role("dialog")
    expect(dialog).to_contain_text("Xác nhận người bán thắng?")
    dialog.get_by_role("button", name="Xác nhận", exact=True).click()
    expect(card.get_by_text("Đã giải quyết").first).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the dispute is resolved for the seller")
def resolved(world: World) -> None:
    w = _care(world)
    member = _bag(world)["member"]
    actor = Actor("care", member["token"], "user", member["user_id"])
    dispute = d.get_dispute(w, actor, w.data["dispute_id"])
    assert dispute.get("status") == d.RESOLVED, dispute
    assert dispute.get("ruling") == "DISPUTE_RULING_SELLER_FAVOUR", dispute


@then("audit names the care member for the decision")
def audited(world: World) -> None:
    dispute_id = _care(world).data["dispute_id"]
    actor = _bag(world)["member"]["user_id"]
    assert ue.wait_until(
        lambda: len(aud.events_for(world, "dispute", dispute_id, action="dispute.resolve")) >= 2,
        20,
    ), f"no dispute.resolve events for {dispute_id}"
    found = aud.events_for(world, "dispute", dispute_id, action="dispute.resolve")
    assert {e.get("actorId") for e in found} == {actor}, found


@then(parsers.parse('the dispute page says "{message}" to the voucher member'))
def page_refused(world: World, message: str) -> None:
    sign_in_admin_app(world, _bag(world)["voucher"]["token"])
    goto_streamed(world.page, admin_url(world, DISPUTES))
    expect(world.page.get_by_text(message).first).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the voucher member's ListDisputes call answers HTTP 403")
def call_refused(world: World) -> None:
    resp = ue.call(LIST_DISPUTES, {}, _bag(world)["voucher"]["token"])
    assert resp.status_code == 403, f"{resp.status_code} {resp.text[:300]}"
