"""Binds order/dispute_holds.feature (disputes-in-apps)."""

from __future__ import annotations

import pytest
from playwright.sync_api import expect
from pytest_bdd import given, parsers, scenarios, then, when

from config.settings import get_settings
from src.constants import PageName, timeouts
from src.core.base_page import goto_streamed
from tests.e2e.flows.auth_flow import sign_in_admin_app
from tests.e2e.step_definitions.dispute_cases_steps import choose_ruling, detail_card
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import audit_support as aud
from tests.e2e.support import dde_support as d
from tests.e2e.support import dispute_cases_ui_support as ui
from tests.e2e.support import dispute_holds_support as h
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support import staff_support as st
from tests.e2e.support.oic_order_support import OicWorld, code_of, ok
from tests.e2e.support.world import World

scenarios("order/dispute_holds.feature")

HELD_SENTENCE = "Tiền của đơn này được giữ đến khi có kết quả."
AWARD_LABEL = "Số tiền người mua được nhận"


@pytest.fixture
def dh():
    return OicWorld()


@given("an order of 500000 paid online whose return of 200000 the seller rejected")
def rejected_online_return(dh: OicWorld) -> None:
    ui.seed(dh, "rejected")


@when("the buyer disputes the return in the browser")
def dispute_in_browser(world: World, dh: OicWorld) -> None:
    card = h.open_card(world, dh, "buyer")
    button = card.get_by_test_id("undo-action-dispute")
    world.get_page(PageName.ORDER_DETAIL).wait_until_interactive(button)
    button.click()
    world.page.get_by_label("Lý do khiếu nại").select_option("NOT_AS_DESCRIBED")
    world.page.get_by_label("Mô tả").fill("Hàng không đúng mô tả")
    world.page.get_by_test_id("dispute-submit").click()
    (dispute,) = d.remember_order_disputes(dh, dh.actors["buyer"], dh.orders["order"])
    dh.data["dispute_id"] = dispute["id"]
    expect(world.page.get_by_test_id("dispute-item").first).to_be_visible(timeout=timeouts.DEFAULT)


@then("both parties read the dispute before the ruling and the seller has one notice 130")
def read_before_ruling(world: World, dh: OicWorld) -> None:
    for who in ("buyer", "seller"):
        h.wait_stage(dh, dh.actors[who], h.IN_DISPUTE)
    for who in ("buyer", "seller"):
        card = h.open_card(world, dh, who)
        expect(card.get_by_test_id("undo-badge")).to_have_text("Đang khiếu nại")
        expect(card.get_by_test_id("undo-action-dispute")).to_have_count(0)
    expect(card).to_contain_text(HELD_SENTENCE)
    record = world.page.get_by_test_id("seller-dispute").filter(visible=True)
    expect(record).to_contain_text("Hàng không đúng mô tả")
    h.notice_once(dh, "seller", "DISPUTE_OPENED_SELLER")


@when(
    parsers.parse(
        'a member of staff finds the dispute in the queue "Đang khiếu nại", '
        "investigates and awards {amount:d}"
    )
)
def staff_award(world: World, dh: OicWorld, amount: int) -> None:
    member = st.create_member_through_gateway(
        aud.admin_token(world), ["dispute.view", "dispute.decide"]
    )
    world.context.clear_cookies()
    sign_in_admin_app(world, member["token"])
    h.queue_link(world, world.page, dh.data["dispute_id"]).click()
    card = detail_card(world.page)
    start = card.get_by_role("button", name="Bắt đầu điều tra", exact=True)
    world.get_page(PageName.ORDER_DETAIL).wait_until_interactive(start)
    start.click()
    resolve = card.get_by_role("button", name="Giải quyết", exact=True)
    expect(resolve).to_be_visible(timeout=timeouts.NAVIGATION)
    choose_ruling(card, "Người mua thắng")
    card.get_by_label(AWARD_LABEL).fill(str(amount))
    resolve.click()
    dialog = card.page.get_by_role("dialog")
    expect(dialog).to_contain_text(h.money(amount))
    expect(dialog).not_to_contain_text("toàn bộ")
    dialog.get_by_role("button", name="Xác nhận", exact=True).click()
    expect(card.get_by_text("Đã giải quyết").first).to_be_visible(timeout=timeouts.NAVIGATION)


@then("both cards name 200.000đ asked and 120.000đ awarded by the ruling")
def cards_name_award(world: World, dh: OicWorld) -> None:
    for who in ("buyer", "seller"):
        card = h.open_card(world, dh, who)
        h.wait_card_text(world, card, "Yêu cầu 200.000đ, Agora chấp nhận 120.000đ theo phán quyết.")


@then("the buyer has one notice 131, the seller one 132, and neither has 106 or 107")
def notices_of_award(dh: OicWorld) -> None:
    h.notice_once(dh, "buyer", "RULED_REFUND_BUYER")
    h.notice_once(dh, "seller", "RULED_REFUND_SELLER")
    for who in ("buyer", "seller"):
        h.no_notice(dh, who, "REFUND_DECIDED_BUYER")
        h.no_notice(dh, who, "REFUND_DECIDED_SELLER")


@given("a seller with a credited online sale")
def credited_sale(dh: OicWorld) -> None:
    h.credited_sale(dh)


@given("a cash return of 100000 that the seller decided and reported as paid")
def cash_return(dh: OicWorld) -> None:
    h.reported_cash_return(dh)


@when("the buyer disputes it through the API")
def disputed_through_api(dh: OicWorld) -> None:
    h.open_dispute(dh)


@then("while the dispute is open the seller card never says the order money is held")
def not_held_in_dispute(world: World, dh: OicWorld) -> None:
    undo = h.wait_stage(dh, dh.actors["seller"], h.IN_DISPUTE)
    assert not undo.get("orderMoneyHeld"), undo
    card = h.open_card(world, dh, "seller")
    expect(card.get_by_test_id("undo-badge")).to_have_text("Đang khiếu nại")
    expect(card).not_to_contain_text(HELD_SENTENCE)


@when("staff rule for the buyer with the whole limit")
def ruled_for_buyer(dh: OicWorld) -> None:
    h.rule(dh, "BUYER_FAVOUR")


@when("the buyer disputes it through the API and staff rule for the seller")
def ruled_for_seller(dh: OicWorld) -> None:
    h.open_dispute(dh)
    h.rule(dh, "SELLER_FAVOUR")


@then("the refund is owed by the ruling and the wallet holds its cash")
def wallet_holds(dh: OicWorld) -> None:
    undo = h.wait_stage(dh, dh.actors["seller"], h.SELLER_OWES_RULED)
    dh.data["cash"] = int(undo["money"])
    h.until(lambda: h.held_for_rulings(dh) == dh.data["cash"], "the held cash")


def _wallet(world: World, dh: OicWorld):
    h.sign_in(world, dh.actors["seller"])
    base = get_settings().seller_base_url.rstrip("/")
    goto_streamed(world.page, f"{base}/seller/wallet")
    page = world.get_page(PageName.SELLER_WALLET)
    expect(page.payout_button).to_be_visible(timeout=timeouts.NAVIGATION)
    return page


@then("the wallet page names the held cash and the seller card never says the order money is held")
def wallet_line(world: World, dh: OicWorld) -> None:
    line = _wallet(world, dh).ruled_cash_line
    expect(line).to_contain_text(h.money(dh.data["cash"]))
    card = h.open_card(world, dh, "seller")
    expect(card).not_to_contain_text(HELD_SENTENCE)


@then("the notices 133 and 134 exist once")
def notices_owed(dh: OicWorld) -> None:
    h.notice_once(dh, "buyer", "SELLER_OWES_RULED_BUYER")
    h.notice_once(dh, "seller", "SELLER_OWES_RULED_SELLER")


@when("the buyer confirms the cash through the API")
def confirms_cash(dh: OicWorld) -> None:
    ok(r.confirm_cash_received(dh, dh.actors["buyer"], dh.data["return_id"]))


@then("no cash is held for a ruling and the wallet page has no line")
def no_line(world: World, dh: OicWorld) -> None:
    h.until(lambda: h.held_for_rulings(dh) == 0, "no held cash")
    expect(_wallet(world, dh).ruled_cash_line).to_have_count(0)


@then("the refund is done and the notices 135 and 136 exist once")
def lost(dh: OicWorld) -> None:
    h.wait_stage(dh, dh.actors["buyer"], h.UNDO_DONE)
    h.notice_once(dh, "buyer", "DISPUTE_NOT_UPHELD_BUYER")
    h.notice_once(dh, "seller", "DISPUTE_NOT_UPHELD_SELLER")


@then(parsers.parse('a second dispute of the return fails with "{code}"'))
def second_dispute(dh: OicWorld, code: str) -> None:
    resp = d.create_dispute(dh, dh.actors["buyer"], dh.orders["order"], dh.data["return_id"])
    assert code_of(resp) == code, f"{resp.status_code}: {resp.text[:400]}"


@given("a completed cash order whose rejected return the buyer disputes")
def completed_and_disputed(dh: OicWorld) -> None:
    h.completed_order_in_dispute(dh)


def _ask_deletion(dh: OicWorld, who: str):
    return ad.request_deletion(dh.actors[who].token, get_settings().seed_password)


@when("the buyer and the seller ask for the deletion of their accounts")
def ask_both(dh: OicWorld) -> None:
    dh.responses["deletions"] = [_ask_deletion(dh, who) for who in ("buyer", "seller")]


@then("both are refused for open returns and for nothing else")
def refused_for_returns(dh: OicWorld) -> None:
    for resp in dh.responses["deletions"]:
        assert resp.status_code != 200, resp.text
        assert ad.carries_reason(resp, "OPEN_RETURNS"), resp.text
        for other in ("OPEN_ORDERS", "OPEN_REFUNDS", "WALLET_BALANCE"):
            assert not ad.carries_reason(resp, other), f"{other}: {resp.text}"


@when("staff reject the dispute")
def staff_reject(dh: OicWorld) -> None:
    ok(d.resolve(dh, d.admin(dh), dh.data["dispute_id"], d.REJECTED))


@then("the return is rejected again and the deletion of the buyer is accepted")
def accepted(dh: OicWorld) -> None:
    h.wait_stage(dh, dh.actors["buyer"], h.RETURN_REJECTED)
    resp = _ask_deletion(dh, "buyer")
    assert resp.status_code == 200, f"{resp.status_code}: {resp.text[:400]}"


@when("the buyer opens a dispute of the order without naming the return")
def dispute_without_return(dh: OicWorld) -> None:
    dh.responses["call"] = d.create_dispute(dh, dh.actors["buyer"], dh.orders["order"], "")


@then(parsers.parse('the call fails with "{code}" and the return still allows a dispute'))
def still_allows(dh: OicWorld, code: str) -> None:
    resp = dh.responses["call"]
    assert code_of(resp) == code, f"{resp.status_code}: {resp.text[:400]}"
    undo = h.undo_of(dh, dh.actors["buyer"])
    assert undo.get("stage") == h.RETURN_REJECTED, undo
    assert h.DISPUTE_ACTION in undo.get("allowedActions", []), undo
