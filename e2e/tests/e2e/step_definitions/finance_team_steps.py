"""Steps for admin/finance_team.feature (change finance-rights).

The seller, the buyer, the paid order and the payout request are the payment-ledger and payout
queue steps; the staff members are made through the gateway by `staff_support`.
"""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import admin_payments_page as ui_payments
from src.pages import admin_payouts_page as ui
from src.pages.admin_payments_page import AdminPaymentsPage
from src.pages.admin_payouts_page import AdminPayoutsPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.step_definitions.payout_queue_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.payout_queue_steps import RESOLVE_ACTION, _history
from tests.e2e.step_definitions.plp_steps import _actor, _paid
from tests.e2e.support import audit_support as aud
from tests.e2e.support import plp_support as p
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

LIST_PAYOUTS = "/platform.payment.v1.PaymentService/ListPayouts"
REFUND_ACTION = "order.goodwill_refund"


@given("a payout team member and a voucher team member created through the gateway")
def payout_members(world: World) -> None:
    owner = aud.admin_token(world)
    st.bag(world).update(
        decider=st.create_member_through_gateway(owner, ["payout.view", "payout.decide"]),
        voucher=st.create_member_through_gateway(owner, ["voucher.view"]),
    )


@given("a payment team member with payment.view and payment.refund created through the gateway")
def payment_member(world: World) -> None:
    owner = aud.admin_token(world)
    st.bag(world)["refunder"] = st.create_member_through_gateway(
        owner, ["payment.view", "payment.refund"]
    )


@when(
    parsers.parse(
        'the payout team member rejects the payout on the payout page with the reason "{reason}"'
    )
)
def reject_payout(world: World, plp, reason: str) -> None:
    sign_in_admin_app(world, st.bag(world)["decider"]["token"])
    page = AdminPayoutsPage(world.page)
    page.open()
    page.press(page.find_row(plp.data["banned_payout"]["name"]), ui.REJECT)
    expect(page.dialog).to_be_visible(timeout=timeouts.DEFAULT)
    page.dialog.get_by_label(ui.REASON_FIELD).fill(reason)
    page.press(page.dialog, ui.CONFIRM_REJECT)
    expect(page.page.get_by_text(ui.REJECTED_TOAST).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then("the payout of the seller is rejected")
def payout_rejected(plp) -> None:
    payout_id = plp.data["banned_payout"]["id"]
    found = [x for x in _history(plp) if x["id"] == payout_id]
    assert [x["status"] for x in found] == ["PAYOUT_STATUS_REJECTED"], found


@then("audit names the payout team member for the decision of the payout")
def payout_audited(world: World, plp) -> None:
    payout_id = plp.data["banned_payout"]["id"]
    assert ue.wait_until(
        lambda: aud.events_for(world, "payout", payout_id, action=RESOLVE_ACTION), 20
    ), "no audit event"
    aud.assert_one_event(
        world,
        target_type="payout",
        target_id=payout_id,
        action=RESOLVE_ACTION,
        actor_id=st.bag(world)["decider"]["user_id"],
    )


@then(parsers.parse('the payout page says "{message}" to the voucher member'))
def payout_page_refused(world: World, message: str) -> None:
    world.context.clear_cookies()
    sign_in_admin_app(world, st.bag(world)["voucher"]["token"])
    goto_streamed(world.page, admin_url(world, "/admin/payouts"))
    expect(world.page.get_by_text(message).first).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the voucher member's ListPayouts and ResolvePayout calls answer HTTP 403")
def payout_calls_refused(world: World, plp) -> None:
    token = st.bag(world)["voucher"]["token"]
    calls = {
        LIST_PAYOUTS: {"status": "PAYOUT_STATUS_PENDING"},
        st.RESOLVE_PAYOUT: {
            "payoutId": plp.data["banned_payout"]["id"],
            "outcome": "PAYOUT_OUTCOME_COMPLETED",
        },
    }
    for url, body in calls.items():
        resp = ue.call(url, body, token)
        assert resp.status_code == 403, f"{url}: {resp.status_code} {resp.text[:300]}"


@when(
    parsers.parse(
        "the payment team member looks up the paid order and refunds {amount:d} with the reason "
        '"{reason}"'
    )
)
def refund_in_browser(world: World, plp, amount: int, reason: str) -> None:
    sign_in_admin_app(world, st.bag(world)["refunder"]["token"])
    page = AdminPaymentsPage(world.page)
    page.open()
    page.look_up_order(_paid(plp)["order"])
    page.refund(amount, reason)


@then("the payment page lists the goodwill refund of the order after a reload")
def refund_listed(world: World, plp) -> None:
    order_id = _paid(plp)["order"]
    p.wait_payment_status(plp, _actor(plp, "b1"), order_id, p.PARTIALLY_REFUNDED)
    page = AdminPaymentsPage(world.page)
    page.open()
    page.look_up_order(order_id)
    expect(page.page.get_by_text(ui_payments.GOODWILL_REASON).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then(parsers.parse("the buyer reads the payment as partially refunded by {amount:d}"))
def partially_refunded(plp, amount: int) -> None:
    tx = p.wait_payment_status(plp, _actor(plp, "b1"), _paid(plp)["order"], p.PARTIALLY_REFUNDED)
    assert int(tx.get("refundedAmount", 0)) == amount, tx


@then(parsers.parse("audit names the payment team member for the refund of {amount:d}"))
def refund_audited(world: World, plp, amount: int) -> None:
    order_id = _paid(plp)["order"]
    assert ue.wait_until(
        lambda: aud.events_for(world, "order", order_id, action=REFUND_ACTION), 20
    ), "no audit event"
    aud.assert_one_event(
        world,
        target_type="order",
        target_id=order_id,
        action=REFUND_ACTION,
        actor_id=st.bag(world)["refunder"]["user_id"],
        metadata={"goods_amount": str(amount), "shipping_amount": "0"},
    )
