"""Admin payout queue (change admin-payout-queue).

The seller, the aged credit and the ledger assertions are the payment-ledger steps (`plp_steps`);
the payouts are requested and resolved in the browser. The outcome is read back through the
gateway (`ListPayouts`, `ListPayoutHistory`, `QueryAuditLog`).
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
from tests.e2e.support import plp_support as p
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.oic_order_support import Actor, ok, post
from tests.e2e.support.world import World

RESOLVE_ACTION = "payment.resolve_payout"
PENDING = "PAYOUT_STATUS_PENDING"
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


def _pending_queue(world: World, plp) -> list[dict]:
    rows: list[dict] = []
    cursor = ""
    for _ in range(ui.MAX_PAGES):
        page = {"pageSize": 100, "cursor": cursor}
        body = {"status": PENDING, "page": page}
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
    rows = [r for r in _pending_queue(world, plp) if r["payout"]["id"] in ids]
    assert [r["payout"]["id"] for r in rows] == ids, rows
    balance = p.balance(plp, _seller(plp))
    for row, want in zip(rows, wanted, strict=True):
        assert row["payout"]["accountNumber"] == want["number"], row
        assert int(row.get("sellerBalance", 0)) == balance, row
        assert row.get("canComplete") is True, row


def _open_row(world: World, plp, amount: int, action: str) -> AdminPayoutsPage:
    sign_in_admin_app(world, _admin(world, plp).token)
    page = AdminPayoutsPage(world.page)
    page.open()
    page.press(page.find_row(_payout(plp, amount)["name"]), action)
    expect(page.dialog).to_be_visible(timeout=timeouts.DEFAULT)
    return page


@when(parsers.parse("an admin completes the payout of {amount:d} on the payout page"))
def complete_in_browser(world: World, plp, amount: int) -> None:
    page = _open_row(world, plp, amount, ui.COMPLETE)
    expect(page.dialog.get_by_text(_payout(plp, amount)["number"])).to_be_visible()
    page.press(page.dialog, ui.CONFIRM_COMPLETE)
    expect(page.page.get_by_text(ui.COMPLETED_TOAST).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@when(
    parsers.parse(
        'an admin rejects the payout of {amount:d} on the payout page with the reason "{reason}"'
    )
)
def reject_in_browser(world: World, plp, amount: int, reason: str) -> None:
    page = _open_row(world, plp, amount, ui.REJECT)
    page.dialog.get_by_label(ui.REASON_FIELD).fill(reason)
    page.press(page.dialog, ui.CONFIRM_REJECT)
    expect(page.page.get_by_text(ui.REJECTED_TOAST).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@when(parsers.parse("an admin completes the payout of {amount:d} again"))
def complete_again(world: World, plp, amount: int) -> None:
    body = {"payoutId": _payout(plp, amount)["id"], "outcome": "PAYOUT_OUTCOME_COMPLETED"}
    plp.responses["last"] = post(plp, _admin(world, plp), p.PAYMENT, "ResolvePayout", body)


@then("the answer says that the payout was already resolved")
def answer_already_resolved(plp) -> None:
    body = plp.responses["last"].json()
    assert body.get("alreadyResolved") is True, body


@then("the seller has no pending payout")
def no_pending_payout(world: World, plp) -> None:
    pending = [x for x in _history(plp) if x["status"] == PENDING]
    assert not pending, pending
    ids = {x["id"] for x in plp.data["queue_payouts"].values()}
    queued = [r for r in _pending_queue(world, plp) if r["payout"]["id"] in ids]
    assert not queued, queued


@then(f"audit holds 1 {RESOLVE_ACTION} event for each payout")
def audit_per_payout(world: World, plp) -> None:
    for payout in plp.data["queue_payouts"].values():
        deadline = time.monotonic() + 20
        events: list[dict] = []
        while not events and time.monotonic() < deadline:
            events = aud.events_for(world, "payout", payout["id"], action=RESOLVE_ACTION)
            time.sleep(0 if events else 1)
        assert len(events) == 1, events
        assert payout["number"] not in str(events), "bank details reached the audit log"


@then(
    parsers.parse(
        'the wallet page of the seller shows the rejected payout with the reason "{reason}"'
    )
)
def wallet_shows_reason(world: World, reason: str) -> None:
    page = SellerWalletPage(world.page)
    page.navigate()
    row = page.page.get_by_role("row").filter(has_text=reason)
    expect(row).to_have_count(1, timeout=timeouts.NAVIGATION)
    expect(row.get_by_text("Bị từ chối")).to_be_visible()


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
    plp.data["banned_payout"] = {"id": _wait_payout(plp, amount)["id"], "name": name}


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


@when("an admin completes the payout of the banned seller on the payout page with the release")
def release_in_browser(world: World, plp) -> None:
    payout = plp.data["banned_payout"]
    assert ue.wait_until(
        lambda: (_queued_row(world, plp, PENDING, payout["id"]) or {}).get("sellerBanned"),
        p.SETTLE_WAIT_S,
    ), "payment did not learn of the ban"
    sign_in_admin_app(world, _admin(world, plp).token)
    page = AdminPayoutsPage(world.page)
    page.open()
    row = page.find_row(payout["name"])
    expect(row.get_by_text(ui.BANNED_BADGE)).to_be_visible(timeout=timeouts.DEFAULT)
    page.press(row, ui.COMPLETE)
    expect(page.dialog.get_by_text(ui.BANNED_DIALOG_TEXT)).to_be_visible(timeout=timeouts.DEFAULT)
    page.press(page.dialog, ui.CONFIRM_RELEASE)
    expect(page.page.get_by_text(ui.COMPLETED_TOAST).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then("the payout of the banned seller is completed")
def banned_payout_completed(world: World, plp) -> None:
    payout_id = plp.data["banned_payout"]["id"]
    assert _queued_row(world, plp, "PAYOUT_STATUS_COMPLETED", payout_id), payout_id


@then("audit holds the release of the payout of the banned seller")
def audit_holds_the_release(world: World, plp) -> None:
    payout_id = plp.data["banned_payout"]["id"]
    assert ue.wait_until(
        lambda: aud.events_for(world, "payout", payout_id, action=RESOLVE_ACTION), 20
    ), "no audit event"
    aud.assert_one_event(
        world,
        target_type="payout",
        target_id=payout_id,
        action=RESOLVE_ACTION,
        actor_id=ue.user_id_of(_admin(world, plp).token),
        metadata={"release_banned": "true"},
    )
