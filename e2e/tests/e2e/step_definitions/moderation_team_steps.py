"""Steps for admin/moderation_team.feature (change moderation-rights)."""

from __future__ import annotations

import uuid

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.admin_moderation_page import AdminModerationPage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.step_definitions import listing_moderation_ui_steps as mod
from tests.e2e.support import audit_support as aud
from tests.e2e.support import report_support as rs
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.oic_order_support import Actor
from tests.e2e.support.world import World

MODERATION_PERMISSIONS = [
    "moderation.view",
    "moderation.decide",
    "report.view",
    "report.decide",
    "review.view",
    "review.hide",
]
PAGES = ["/admin/listings", "/admin/reports", "/admin/reviews"]
QUEUE = "/platform.listing.v1.ListingService/ListModerationQueue"
LIST_REPORTS = "/platform.engagement.v1.EngagementService/ListReports"
HIDE_REVIEW = "/platform.engagement.v1.EngagementService/HideReview"


def _bag(world: World) -> dict:
    return world.state.extra.setdefault("modteam", {})


def _goto(world: World, path: str) -> AdminModerationPage:
    goto_streamed(world.page, admin_url(world, path))
    return AdminModerationPage(world.page)


def _report_row(world: World):
    page = _goto(world, "/admin/reports")
    row = page.find_row(_bag(world)["reported_id"])
    assert row is not None, "report for the listing is not in the open reports"
    return page, row


@given("a seller with a flagged listing and a listing that a buyer has reported")
def seller_and_report(world: World) -> None:
    mod.seller_clean_and_flagged(world)
    mod.fresh_buyer(world)
    x = mod._x(world)
    buyer = x["buyer"]
    actor = Actor(buyer["username"], buyer["token"], "buyer", buyer["id"])
    resp = rs.create_report(actor, x["clean_id"], "scam", "Hàng nhái")
    assert resp.status_code == 200, f"CreateReport {resp.status_code}: {resp.text}"
    _bag(world).update(
        flagged_id=x["flagged_id"],
        flagged_title=x["flagged_title"],
        reported_id=x["clean_id"],
        report_id=resp.json()["report"]["id"],
    )


@given("a moderation team member created through the gateway")
def moderation_member(world: World) -> None:
    _bag(world)["moderator"] = st.create_member_through_gateway(
        aud.admin_token(world), MODERATION_PERMISSIONS
    )


@given("a voucher team member created through the gateway for the moderation check")
def voucher_member(world: World) -> None:
    _bag(world)["voucher"] = st.create_member_through_gateway(aud.admin_token(world))


@when("the moderation member approves the flagged listing in the queue")
def approve_in_queue(world: World) -> None:
    sign_in_admin_app(world, _bag(world)["moderator"]["token"])
    page = _goto(world, "/admin/listings")
    row = page.find_row(_bag(world)["flagged_title"])
    assert row is not None, "flagged listing is not in the moderation queue"
    page.press(row, "Duyệt")
    page.press(page.dialog, "Xác nhận duyệt")
    expect(world.page.get_by_text("Đã duyệt tin đăng.").first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@when("the moderation member bans the reported listing from the report page")
def ban_from_reports(world: World) -> None:
    page, row = _report_row(world)
    page.press(row, "Xử lý tin đăng")
    dialog = page.dialog
    expect(dialog).to_be_visible(timeout=timeouts.NAVIGATION)
    page.choose(dialog, "Quyết định", "Khóa")
    page.choose(dialog, "Lý do", "Hàng giả")
    page.confirm(dialog)
    expect(dialog).to_be_hidden(timeout=timeouts.NAVIGATION)


@when("the moderation member closes the report on the report page")
def close_report(world: World) -> None:
    page, row = _report_row(world)
    page.press(row, "Đóng báo cáo")
    dialog = page.dialog
    expect(dialog).to_be_visible(timeout=timeouts.NAVIGATION)
    page.choose(dialog, "Kết quả", "Đã xử lý")
    page.fill_note(dialog, f"Đã khóa tin đăng {uuid.uuid4().hex[:6]}")
    page.confirm(dialog)
    expect(world.page.get_by_text("Đã đóng báo cáo.").first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then("the flagged listing is on sale for visitors")
def flagged_on_sale(world: World) -> None:
    code, body = mod._status(None, _bag(world)["flagged_id"])
    assert code == 200, f"{code} {body}"
    assert body["listing"]["status"] == "LISTING_STATUS_PUBLISHED", body


@then("the reported listing is gone for visitors")
def reported_gone(world: World) -> None:
    mod._assert_not_found(_bag(world)["reported_id"])


@then("the report is closed")
def report_closed(world: World) -> None:
    b = _bag(world)
    token = b["moderator"]["token"]
    moderator = Actor("moderator", token, "user", b["moderator"]["user_id"])
    stored = rs.reports_of(moderator, b["reported_id"])
    assert [r["status"] for r in stored] == ["REPORT_STATUS_ACTIONED"], stored


@then("audit names the moderation member for each of the three decisions")
def decisions_audited(world: World) -> None:
    b = _bag(world)
    actor = b["moderator"]["user_id"]
    decisions = [
        ("listing", b["flagged_id"], "listing.moderate", {"decision": "approve"}),
        ("listing", b["reported_id"], "listing.moderate", {"decision": "ban"}),
        ("report", b["report_id"], "report.resolve", None),
    ]
    for target_type, target_id, action, metadata in decisions:
        assert ue.wait_until(
            lambda t=target_type, i=target_id, a=action: aud.events_for(world, t, i, action=a), 20
        ), f"no {action} event for {target_id}"
        aud.assert_one_event(
            world,
            target_type=target_type,
            target_id=target_id,
            action=action,
            actor_id=actor,
            metadata=metadata,
        )


@then(parsers.parse('the moderation pages say "{message}" to the voucher member'))
def pages_refused(world: World, message: str) -> None:
    sign_in_admin_app(world, _bag(world)["voucher"]["token"])
    for path in PAGES:
        goto_streamed(world.page, admin_url(world, path))
        expect(world.page.get_by_text(message).first).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the voucher member's ListModerationQueue, ListReports and HideReview calls answer HTTP 403")
def calls_refused(world: World) -> None:
    token = _bag(world)["voucher"]["token"]
    calls = {
        QUEUE: {},
        LIST_REPORTS: {},
        HIDE_REVIEW: {"reviewId": str(uuid.uuid4()), "reasonCode": "HIDE_REVIEW_REASON_SPAM"},
    }
    for url, body in calls.items():
        resp = ue.call(url, body, token)
        assert resp.status_code == 403, f"{url}: {resp.status_code} {resp.text[:300]}"
