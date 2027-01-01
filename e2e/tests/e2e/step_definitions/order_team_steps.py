"""Steps for admin/order_team.feature (change order-team-rights)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.admin_orders_page import AdminOrdersPage
from src.pages.admin_returns_page import AdminReturnsPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import prm_rma_support as rma
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

PERMISSIONS = ["order.view", "order.edit", "return.view", "return.decide"]
FORCE_FAIL = f"{o.ORDER}/ForceFailSaga"
RESOLVE_FLAG = f"{o.ORDER}/ResolveSellerCodFlag"
DEACTIVATE_VOUCHER = f"{o.PROMO}/DeactivateVoucher"


@given("a seller has a paid order and a waiting return")
def paid_order_and_return(world: World) -> None:
    w = o.OicWorld()
    seller = o.register(w, "seller", "seller")
    buyer = o.register(w, "buyer", "buyer")
    o.create_listing(w, "goods", seller, stock=5)
    paid = o.place_order(w, buyer, "goods", 1, method=o.ONLINE)
    o.put_in_status(w, paid, buyer, seller, o.PAID)
    returned = o.place_order(w, buyer, "goods", 1)
    o.put_in_status(w, returned, buyer, seller, o.SHIPPED)
    ret = rma.new_return(w, buyer, returned, 10_000)
    st.bag(world).update(
        w=w,
        seller_id=seller.user_id,
        buyer=buyer,
        paid_order=paid,
        returned_order=returned,
        return_id=ret["id"],
    )


@given("an order team member created through the gateway")
def order_member(world: World) -> None:
    b = st.bag(world)
    b["owner"] = aud.admin_token(world)
    b.update(st.create_member_through_gateway(b["owner"], PERMISSIONS))


@when("the member filters the order list by the seller")
def filter_orders(world: World) -> None:
    b = st.bag(world)
    sign_in_admin_app(world, b["token"])
    orders = AdminOrdersPage(world.page)
    orders.navigate()
    orders.filter_by_seller(b["seller_id"])
    expect(orders.order_link(b["paid_order"])).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the member opens the paid order and ships it")
def open_and_ship(world: World) -> None:
    b = st.bag(world)
    orders = AdminOrdersPage(world.page)
    orders.order_link(b["paid_order"]).click()
    world.page.wait_for_url(f"**/admin/orders/{b['paid_order']}", timeout=timeouts.NAVIGATION)
    orders.ship()
    expect(orders.ship_button).to_have_count(0, timeout=timeouts.NAVIGATION)


@when("the member approves the waiting return in the queue")
def approve_return(world: World) -> None:
    b = st.bag(world)
    returns = AdminReturnsPage(world.page)
    returns.navigate()
    returns.filter_by_seller(b["seller_id"])
    returns.approve(b["returned_order"])
    expect(returns.approve_button(b["returned_order"])).to_have_count(
        0, timeout=timeouts.NAVIGATION
    )


@then("the order is shipped and the return is approved")
def new_states(world: World) -> None:
    b = st.bag(world)
    w, buyer = b["w"], b["buyer"]
    o.wait_status(w, buyer, b["paid_order"], o.SHIPPED)
    assert ue.wait_until(
        lambda: rma.return_status(w, buyer, b["return_id"]) == rma.APPROVED, rma.SETTLE_WAIT_S
    ), rma.return_status(w, buyer, b["return_id"])


@then("the audit log names the member for the opened order, the shipment and the return")
def audit_names_member(world: World) -> None:
    b = st.bag(world)
    for target_type, target_id, action in (
        ("order", b["paid_order"], "order.staff_view"),
        ("order", b["paid_order"], "order.admin_status_update"),
        ("return_request", b["return_id"], "return.admin_status_update"),
    ):
        found = aud.events_for(world, target_type, target_id, action=action)
        assert found and {e.get("actorId") for e in found} == {
            b["user_id"]
        }, f"{action} of {target_id}: {found}"


@then(parsers.parse('the page "{path}" says "{message}"'))
def page_refuses(world: World, path: str, message: str) -> None:
    goto_streamed(world.page, admin_url(world, path))
    expect(world.page.get_by_text(message).first).to_be_visible(timeout=timeouts.NAVIGATION)


@then(
    "the calls DeactivateVoucher, ForceFailSaga and ResolveSellerCodFlag with the member's token "
    "answer HTTP 403"
)
def calls_refused(world: World) -> None:
    b = st.bag(world)
    calls = {
        DEACTIVATE_VOUCHER: {"voucherId": "none"},
        FORCE_FAIL: {"orderId": b["paid_order"]},
        RESOLVE_FLAG: {"id": "none", "outcome": "SELLER_COD_FLAG_OUTCOME_DISMISSED", "note": "e2e"},
    }
    for path, body in calls.items():
        resp = ue.call(path, body, b["token"])
        assert resp.status_code == 403, f"{path}: {resp.status_code} {resp.text[:300]}"


@when("the member opens the admin app")
def member_opens_app(world: World) -> None:
    sign_in_admin_app(world, st.bag(world)["token"])
