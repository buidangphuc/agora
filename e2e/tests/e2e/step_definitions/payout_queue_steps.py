"""Admin payout queue (change admin-payout-queue).

The seller, the aged credit and the ledger assertions are the payment-ledger steps (`plp_steps`);
a payout is approved, paid, rejected and returned in the browser. The outcome is read back through
the gateway (`ListPayouts`, `ListPayoutHistory`, `QueryAuditLog`, `ListNotifications`).
"""

from __future__ import annotations

import time
import uuid

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages import SellerWalletPage
from src.pages import admin_payouts_page as ui
from src.pages.admin_payouts_page import AdminPayoutsPage
from tests.e2e.flows.auth_flow import session_cookies, sign_in_admin_app
from tests.e2e.step_definitions.payout_kyc_gate_steps import *  # noqa: F401,F403
from tests.e2e.support import audit_support as aud
from tests.e2e.support import order_work_support as ow
from tests.e2e.support import plp_support as p
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.oic_order_support import Actor, ok, post
from tests.e2e.support.world import World

RESOLVE_ACTION = "payment.resolve_payout"
PENDING = "PAYOUT_STATUS_PENDING"
PROCESSING = "PAYOUT_STATUS_PROCESSING"
APPROVED = "PAYOUT_OUTCOME_APPROVED"
COMPLETED = "PAYOUT_OUTCOME_COMPLETED"
REJECTED = "PAYOUT_OUTCOME_REJECTED"
FAILED = "PAYOUT_OUTCOME_FAILED"
WRONG_ACCOUNT_TEXT = "thông tin tài khoản nhận tiền chưa đúng"
NOTICE = "NOTIFICATION_CODE_{}"
ACCOUNT_NUMBERS = ("0123456789", "9876543210")


def _seller(plp) -> Actor:
    return plp.actors["seller"]


def _admin(world: World, plp) -> Actor:
    if "admin" not in plp.actors:
        plp.actors["admin"] = Actor(username="admin", token=aud.admin_token(world), role="admin")
    return plp.actors["admin"]


def _payout(plp, amount: int) -> dict:
    return plp.data["queue_payouts"][amount]


def _history(plp) -> list[dict]:
    return p.payout_history(plp, _seller(plp))


def _wait_payout(plp, amount: int) -> dict:
    deadline = time.monotonic() + p.SETTLE_WAIT_S
    while time.monotonic() < deadline:
        found = [x for x in _history(plp) if int(x["amount"]) == amount]
        if found:
            assert len(found) == 1, found
            return found[0]
        time.sleep(0.5)
    raise AssertionError(f"no payout request of {amount} exists: {_history(plp)}")


def _queue(world: World, plp, status: str) -> list[dict]:
    rows: list[dict] = []
    cursor = ""
    for _ in range(ui.MAX_PAGES):
        page = {"pageSize": 100, "cursor": cursor}
        body = {"status": status, "page": page}
        data = ok(post(plp, _admin(world, plp), p.PAYMENT, "ListPayouts", body))
        rows += data.get("rows", [])
        cursor = (data.get("page") or {}).get("nextCursor", "")
        if not cursor:
            return rows
    raise AssertionError("ListPayouts paging did not terminate")


@when(parsers.parse("the seller requests payouts of {first:d} and {second:d} on the wallet page"))
def request_in_browser(world: World, plp, first: int, second: int) -> None:
    world.context.add_cookies(session_cookies(world.settings, _seller(plp).token))
    page = SellerWalletPage(world.page)
    suffix = uuid.uuid4().hex[:8].upper()
    payouts = plp.data["queue_payouts"] = {}
    for amount, number in zip((first, second), ACCOUNT_NUMBERS, strict=True):
        name = f"E2E {suffix} {amount}"
        page.navigate()
        expect(page.payout_button).to_be_enabled(timeout=timeouts.NAVIGATION)
        page.wait_until_interactive(page.payout_button)
        page.payout_button.click()
        page.confirm_dialog.get_by_label("Số tiền", exact=False).fill(str(amount))
        page.fill_bank_details(account_number=number, account_name=name)
        page.confirm_payout.click()
        expect(page.confirm_dialog).to_have_count(0, timeout=timeouts.NAVIGATION)
        payouts[amount] = {
            "id": _wait_payout(plp, amount)["id"],
            "name": name,
            "number": number,
        }


@then("the payout queue lists both payouts oldest first")
def queue_lists_both(world: World, plp) -> None:
    wanted = list(plp.data["queue_payouts"].values())
    ids = [x["id"] for x in wanted]
    rows = [r for r in _queue(world, plp, PENDING) if r["payout"]["id"] in ids]
    assert [r["payout"]["id"] for r in rows] == ids, rows
    balance = p.balance(plp, _seller(plp))
    for row, want in zip(rows, wanted, strict=True):
        assert row["payout"]["accountNumber"] == want["number"], row
        assert int(row.get("sellerBalance", 0)) == balance, row
        assert row.get("canApprove") is True, row


def _open_row(world: World, plp, payout: dict, action: str, status: str = "") -> AdminPayoutsPage:
    sign_in_admin_app(world, _admin(world, plp).token)
    page = AdminPayoutsPage(world.page)
    page.open(status)
    page.press(page.find_row(payout["name"]), action)
    expect(page.dialog).to_be_visible(timeout=timeouts.DEFAULT)
    return page


def _confirm(page: AdminPayoutsPage, button: str, toast: str) -> None:
    page.press(page.dialog, button)
    expect(page.page.get_by_text(toast).first).to_be_visible(timeout=timeouts.NAVIGATION)


def _resolve(world: World, plp, payout_id: str, outcome: str, **extra):
    body = {"payoutId": payout_id, "outcome": outcome, **extra}
    return post(plp, _admin(world, plp), p.PAYMENT, "ResolvePayout", body)


def _approve_through_api(world: World, plp, payout: dict) -> None:
    ok(_resolve(world, plp, payout["id"], APPROVED))
    row = _queued_row(world, plp, PROCESSING, payout["id"])
    assert row, payout
    payout["code"] = row["payout"]["transferCode"]


def _notices(world: World, plp, code: str) -> list[dict]:
    return ow.matching(plp, _seller(plp), code=NOTICE.format(code))


def _told_once(world: World, plp, codes: tuple[str, ...]) -> None:
    for code in codes:
        assert ow.wait_count(plp, _seller(plp), code=NOTICE.format(code)), f"no {code}"
    ow.settle(plp, _seller(plp), code=NOTICE.format(codes[-1]))
    for code in codes:
        found = _notices(world, plp, code)
        assert len(found) == 1, f"{code}: {found}"


@when(parsers.parse("an admin approves the payout of {amount:d} on the payout page"))
def approve_in_browser(world: World, plp, amount: int) -> None:
    payout = _payout(plp, amount)
    page = _open_row(world, plp, payout, ui.APPROVE)
    expect(page.dialog.get_by_text(payout["number"])).to_be_visible()
    _confirm(page, ui.CONFIRM_APPROVE, ui.APPROVED_TOAST)


@then(parsers.parse("the payout of {amount:d} waits for its transfer"))
def waits_for_transfer(world: World, plp, amount: int) -> None:
    payout = _payout(plp, amount)
    row = _queued_row(world, plp, PROCESSING, payout["id"])
    assert row, f"the payout of {amount} is not PROCESSING"
    assert row["payout"]["accountNumber"] == payout["number"], row
    assert row["payout"].get("transferCode"), row
    assert not row["payout"].get("paidAt"), row
    payout["code"] = row["payout"]["transferCode"]
    entries = p.rows(plp, _seller(plp), "PAYOUT", -amount)
    assert [e.get("entryStatus") for e in entries] == ["WALLET_ENTRY_STATUS_PENDING"], entries
    assert ow.wait_count(plp, _seller(plp), code=NOTICE.format("PAYOUT_APPROVED_SELLER")), (
        "the seller was not told of the approval"
    )
    assert not _notices(world, plp, "PAYOUT_PAID_SELLER")


def _open_transfer(world: World, plp, payout: dict) -> AdminPayoutsPage:
    page = _open_row(world, plp, payout, ui.PAID, "processing")
    expect(page.dialog).to_contain_text(payout["code"])
    expect(page.dialog.get_by_role("textbox")).to_have_count(0)
    return page


@when(parsers.parse("an admin records the transfer of the payout of {amount:d} on the payout page"))
def record_transfer(world: World, plp, amount: int) -> None:
    page = _open_transfer(world, plp, _payout(plp, amount))
    _confirm(page, ui.CONFIRM_PAID, ui.PAID_TOAST)


@when(
    parsers.parse(
        "an admin rejects the payout of {amount:d} on the payout page for wrong bank details"
    )
)
def reject_in_browser(world: World, plp, amount: int) -> None:
    page = _open_row(world, plp, _payout(plp, amount), ui.REJECT)
    page.choose_reason(WRONG_ACCOUNT_TEXT)
    _confirm(page, ui.CONFIRM_REJECT, ui.REJECTED_TOAST)


@when(parsers.parse("an admin records the same transfer of the payout of {amount:d} again"))
def record_transfer_again(world: World, plp, amount: int) -> None:
    plp.responses["last"] = _resolve(world, plp, _payout(plp, amount)["id"], COMPLETED)


@given(parsers.parse("the payout of {amount:d} is approved"))
def payout_is_approved(world: World, plp, amount: int) -> None:
    _approve_through_api(world, plp, _payout(plp, amount))


@when(parsers.parse("an admin opens the transfer of the payout of {amount:d} on the payout page"))
def open_transfer(world: World, plp, amount: int) -> None:
    plp.data["open_transfer"] = (
        _open_transfer(world, plp, _payout(plp, amount)),
        _payout(plp, amount),
    )


@when(parsers.parse("a colleague records that the payout of {amount:d} was not sent"))
def colleague_records_not_sent(world: World, plp, amount: int) -> None:
    ok(_resolve(world, plp, _payout(plp, amount)["id"], FAILED, failure="PAYOUT_FAILURE_NOT_SENT"))


@when("the admin confirms the transfer")
def confirm_open_transfer(plp) -> None:
    page, _ = plp.data["open_transfer"]
    page.press(page.dialog, ui.CONFIRM_PAID)


@then("the dialog stays open with the transfer code and says that the money is back")
def dialog_says_money_is_back(plp) -> None:
    page, payout = plp.data["open_transfer"]
    expect(page.dialog.get_by_text(ui.MONEY_IS_BACK_TEXT)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(page.dialog).to_contain_text(payout["code"])


@then("the answer says that the payout was already resolved")
def answer_already_resolved(plp) -> None:
    body = plp.responses["last"].json()
    assert body.get("alreadyResolved") is True, body


@then("the seller has no pending payout")
def no_pending_payout(world: World, plp) -> None:
    pending = [x for x in _history(plp) if x["status"] == PENDING]
    assert not pending, pending
    ids = {x["id"] for x in plp.data["queue_payouts"].values()}
    queued = [r for r in _queue(world, plp, PENDING) if r["payout"]["id"] in ids]
    assert not queued, queued


def _decisions(world: World, payout: dict, count: int) -> dict[str, dict]:
    deadline = time.monotonic() + 20
    events: list[dict] = []
    while len(events) < count and time.monotonic() < deadline:
        events = aud.events_for(world, "payout", payout["id"], action=RESOLVE_ACTION)
        time.sleep(0 if len(events) >= count else 1)
    time.sleep(ow.SETTLE_S)
    events = aud.events_for(world, "payout", payout["id"], action=RESOLVE_ACTION)
    assert len(events) == count, events
    assert payout["number"] not in str(events), "bank details reached the audit log"
    if payout.get("code"):
        assert payout["code"] not in str(events), "the transfer code reached the audit log"
    return {e["metadata"]["outcome"]: e for e in events}


@then(
    "audit holds the approval and the transfer of the first payout and the rejection of the second"
)
def audit_of_both(world: World, plp) -> None:
    first, second = plp.data["queue_payouts"].values()
    assert set(_decisions(world, first, 2)) == {APPROVED, COMPLETED}
    assert set(_decisions(world, second, 1)) == {REJECTED}


@then(
    "the wallet page of the seller shows the transfer code of the first and the reason of the second"
)
def wallet_shows_both(world: World, plp) -> None:
    first, _ = plp.data["queue_payouts"].values()
    page = SellerWalletPage(world.page)
    page.navigate()
    history = page.page.get_by_role("table", name="Lịch sử rút tiền")
    paid = history.get_by_role("row").filter(has_text=first["code"])
    expect(paid).to_have_count(1, timeout=timeouts.NAVIGATION)
    expect(paid).to_contain_text("Đã chuyển tiền")
    rejected = history.get_by_role("row").filter(has_text=WRONG_ACCOUNT_TEXT)
    expect(rejected).to_have_count(1)
    expect(rejected).to_contain_text("Bị từ chối")


@given(parsers.parse("the seller has requested a payout of {amount:d}"))
def requested_through_the_api(plp, amount: int) -> None:
    name = f"E2E {uuid.uuid4().hex[:8].upper()} {amount}"
    ok(
        post(
            plp,
            _seller(plp),
            p.PAYMENT,
            "RequestPayout",
            {
                "idempotencyKey": uuid.uuid4().hex,
                "amount": amount,
                "bankCode": "VCB",
                "accountNumber": ACCOUNT_NUMBERS[0],
                "accountName": name,
            },
        )
    )
    payout = {
        "id": _wait_payout(plp, amount)["id"],
        "name": name,
        "number": ACCOUNT_NUMBERS[0],
    }
    plp.data.setdefault("queue_payouts", {})[amount] = payout
    plp.data["api_payout"] = payout


@when("the admin bans the seller through SetUserStatus")
def admin_bans_the_seller(world: World, plp) -> None:
    resp = ue.set_user_status(world, ue.user_id_of(_seller(plp).token), "banned")
    assert resp.status_code == 200, f"SetUserStatus(banned): {resp.status_code} {resp.text}"


def _queued_row(world: World, plp, status: str, payout_id: str) -> dict | None:
    body = {"status": status, "page": {"pageSize": 100, "cursor": ""}}
    for _ in range(ui.MAX_PAGES):
        data = ok(post(plp, _admin(world, plp), p.PAYMENT, "ListPayouts", body))
        for row in data.get("rows", []):
            if row["payout"]["id"] == payout_id:
                return row
        cursor = (data.get("page") or {}).get("nextCursor", "")
        if not cursor:
            return None
        body["page"]["cursor"] = cursor
    raise AssertionError("ListPayouts paging did not terminate")


@when("an admin approves the payout of the banned seller on the payout page with the release")
def release_in_browser(world: World, plp) -> None:
    payout = plp.data["api_payout"]
    assert ue.wait_until(
        lambda: (_queued_row(world, plp, PENDING, payout["id"]) or {}).get("sellerBanned"),
        p.SETTLE_WAIT_S,
    ), "payment did not learn of the ban"
    sign_in_admin_app(world, _admin(world, plp).token)
    page = AdminPayoutsPage(world.page)
    page.open()
    row = page.find_row(payout["name"])
    expect(row.get_by_text(ui.BANNED_BADGE)).to_be_visible(timeout=timeouts.DEFAULT)
    page.press(row, ui.APPROVE)
    expect(page.dialog.get_by_text(ui.BANNED_DIALOG_TEXT)).to_be_visible(timeout=timeouts.DEFAULT)
    _confirm(page, ui.CONFIRM_RELEASE, ui.APPROVED_TOAST)


@when("an admin records the transfer of the payout of the banned seller on the payout page")
def record_banned_transfer(world: World, plp) -> None:
    payout = plp.data["api_payout"]
    row = _queued_row(world, plp, PROCESSING, payout["id"])
    assert row, payout
    payout["code"] = row["payout"]["transferCode"]
    page = _open_transfer(world, plp, payout)
    _confirm(page, ui.CONFIRM_PAID, ui.PAID_TOAST)


@then("the payout of the banned seller is completed")
def banned_payout_completed(world: World, plp) -> None:
    payout_id = plp.data["api_payout"]["id"]
    assert _queued_row(world, plp, "PAYOUT_STATUS_COMPLETED", payout_id), payout_id


@then("audit holds the release at the approval and not at the transfer")
def audit_holds_the_release(world: World, plp) -> None:
    decisions = _decisions(world, plp.data["api_payout"], 2)
    actor = ue.user_id_of(_admin(world, plp).token)
    assert decisions[APPROVED]["metadata"].get("release_banned") == "true", decisions
    assert "release_banned" not in decisions[COMPLETED]["metadata"], decisions
    assert {e["actorId"] for e in decisions.values()} == {actor}, decisions


@given("the payout is approved and paid")
def payout_approved_and_paid(world: World, plp) -> None:
    payout = plp.data["api_payout"]
    _approve_through_api(world, plp, payout)
    ok(_resolve(world, plp, payout["id"], COMPLETED))


@when("an admin records on the payout page that the bank returned the payout")
def record_return(world: World, plp) -> None:
    payout = plp.data["api_payout"]
    sign_in_admin_app(world, _admin(world, plp).token)
    page = AdminPayoutsPage(world.page)
    page.open()
    page.press(page.find_by_code(payout["code"], payout["name"]), ui.RETURNED)
    expect(page.dialog).to_be_visible(timeout=timeouts.DEFAULT)
    _confirm(page, ui.CONFIRM_RETURNED, ui.RETURNED_TOAST)


@when("the same return is recorded again")
def record_return_again(world: World, plp) -> None:
    plp.responses["last"] = _resolve(
        world,
        plp,
        plp.data["api_payout"]["id"],
        FAILED,
        failure="PAYOUT_FAILURE_RETURNED_BY_BANK",
    )


@then("the seller is told once each of the approval, the transfer and the return")
def told_of_the_payout(world: World, plp) -> None:
    _told_once(world, plp, ("PAYOUT_APPROVED_SELLER", "PAYOUT_PAID_SELLER", "PAYOUT_FAILED_SELLER"))
