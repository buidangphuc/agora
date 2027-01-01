"""Steps for admin/wallet_corrections.feature (change seller-money-e2e-and-removals)."""

from __future__ import annotations

import re
import uuid

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages import SellerWalletPage
from src.pages import admin_debts_page as ui_debts
from src.pages import admin_wallets_page as ui_wallets
from src.pages.admin_debts_page import AdminDebtsPage
from src.pages.admin_wallets_page import AdminWalletsPage
from tests.e2e.flows.auth_flow import session_cookies, sign_in_admin_app
from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _paid, _price, _seller
from tests.e2e.support import audit_support as aud
from tests.e2e.support import order_work_support as ow
from tests.e2e.support import plp_support as p
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

CREATE_ADJUSTMENT = "/platform.payment.v1.PaymentService/CreateAdjustment"
ADJUST_ACTION = "payment.wallet_adjust"
NOTICE = "NOTIFICATION_CODE_{}"


def _seller_id(plp) -> str:
    return ue.user_id_of(_seller(plp).token)


def _wallet(plp) -> dict:
    return p.o.ok(p.o.post(plp, _seller(plp), p.PAYMENT, "GetWalletBalance", {}))


def _member(world: World, permissions: list[str]) -> dict:
    return st.create_member_through_gateway(aud.admin_token(world), permissions)


@given("a wallet team member with wallet.view and wallet.adjust created through the gateway")
def wallet_member(world: World) -> None:
    st.bag(world)["corrector"] = _member(world, ["wallet.view", "wallet.adjust"])


@then("a member with wallet.view alone gets HTTP 403 for a correction of the sale")
def viewer_cannot_correct(world: World, plp) -> None:
    price = _price(plp, "L")
    sale = p.wait_rows(plp, _seller(plp), p.SETTLEMENT, price, 1)[0]
    body = {
        "sellerId": _seller_id(plp),
        "amount": -475000,
        "reason": "ADJUSTMENT_REASON_WRONG_BOOKING",
        "idempotencyKey": uuid.uuid4().hex,
        "correctsBatchId": sale["batchId"],
        "expectedBalance": 475000,
    }
    resp = ue.call(CREATE_ADJUSTMENT, body, _member(world, ["wallet.view"])["token"])
    assert resp.status_code == 403, f"{resp.status_code} {resp.text[:300]}"


@when(parsers.parse("the member takes {amount:d} out of the wallet by correcting the sale"))
def correct_the_sale(world: World, plp, amount: int) -> None:
    sign_in_admin_app(world, st.bag(world)["corrector"]["token"])
    page = AdminWalletsPage(world.page)
    page.open(_seller_id(plp))
    expect(page.sale_line).to_be_visible(timeout=timeouts.NAVIGATION)
    page.press(page.sale_line, ui_wallets.CORRECT)
    expect(page.dialog.get_by_role("radio", name=ui_wallets.TAKE, exact=True)).to_be_checked()
    field = page.dialog.get_by_label(ui_wallets.AMOUNT_FIELD, exact=True)
    expect(field).to_have_value("475000")
    field.fill(str(amount))
    page.press(page.dialog, ui_wallets.REVIEW)
    page.press(page.dialog, ui_wallets.CONFIRM_CORRECTION)
    expect(page.page.get_by_text(ui_wallets.BOOKED_TOAST).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then(parsers.parse("the seller reads a debt of {amount:d} from a correction of that order"))
def seller_reads_debt(world: World, plp, amount: int) -> None:
    p.wait_balance(plp, _seller(plp), -amount)
    debt = _wallet(plp).get("debt") or {}
    assert debt.get("cause") == "SELLER_DEBT_CAUSE_CORRECTION", debt
    assert debt.get("orderId") == _paid(plp)["order"], debt
    world.context.add_cookies(session_cookies(world.settings, _seller(plp).token))
    page = SellerWalletPage(world.page)
    page.navigate()
    expect(page.page.get_by_test_id("wallet-debt")).to_contain_text(
        "Đang nợ", timeout=timeouts.NAVIGATION
    )


@when(parsers.parse("the member writes off the debt of {amount:d} on the page of debts"))
def write_off(world: World, plp, amount: int) -> None:
    sign_in_admin_app(world, st.bag(world)["corrector"]["token"])
    page = AdminDebtsPage(world.page)
    page.open()
    row = page.find_row(_seller_id(plp))
    expect(row.get_by_text(ui_debts.OPEN_PAYOUTS)).to_have_count(0)
    page.press(row, ui_debts.WRITE_OFF)
    expect(page.dialog).to_contain_text(re.compile(r"Số dư ví: -\D*20\.000"))
    expect(page.dialog.get_by_label(ui_debts.AMOUNT_FIELD, exact=True)).to_have_value(str(amount))
    page.press(page.dialog, ui_debts.REVIEW)
    page.press(page.dialog, ui_debts.CONFIRM_WRITE_OFF)
    expect(page.page.get_by_text(ui_wallets.BOOKED_TOAST).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then("the seller reads no debt")
def no_debt(plp) -> None:
    assert not _wallet(plp).get("debt"), _wallet(plp)


@then("the seller is told once of the debt and once of its end, and not of a correction")
def told_of_the_debt(plp) -> None:
    told = ("DEBT_OPENED_SELLER", "DEBT_CLOSED_SELLER")
    for code in told:
        assert ow.wait_count(plp, _seller(plp), code=NOTICE.format(code)), f"no {code}"
    ow.settle(plp, _seller(plp), code=NOTICE.format(told[-1]))
    for code in told:
        found = ow.matching(plp, _seller(plp), code=NOTICE.format(code))
        assert len(found) == 1, f"{code}: {found}"
    for code in ("WALLET_CREDITED_SELLER", "WALLET_DEBITED_SELLER"):
        assert not ow.matching(plp, _seller(plp), code=NOTICE.format(code)), code


@then("audit names the member for both")
def audit_names_member(world: World, plp) -> None:
    seller_id = _seller_id(plp)
    assert ue.wait_until(
        lambda: len(aud.events_for(world, "user", seller_id, action=ADJUST_ACTION)) >= 2, 20
    ), "no two audit events"
    events = aud.events_for(world, "user", seller_id, action=ADJUST_ACTION)
    assert len(events) == 2, events
    assert {e["actorId"] for e in events} == {st.bag(world)["corrector"]["user_id"]}, events
    assert all(e["metadata"].get("reason") for e in events), events
    assert {int(e["metadata"]["amount"]) for e in events} == {-495000, 20000}, events
