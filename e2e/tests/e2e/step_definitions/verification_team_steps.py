"""Steps for admin/verification_team.feature (change kyc-user-rights)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services.verification_service import VerificationService
from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.admin_kyc_queue_page import AdminKycQueuePage
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import kyc_documents_support as kyc
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

DOCUMENT_URL = "/platform.verification.v1.VerificationService/GetKycDocumentUrl"


def _find_row(world: World):
    page = AdminKycQueuePage(world.page)
    sub_id = st.bag(world)["submission_id"]
    row = page.row(sub_id)
    for _ in range(100):
        page.table.wait_for(timeout=timeouts.NAVIGATION)
        if row.count() or not page.next_link.count():
            break
        href = page.next_link.first.get_attribute("href") or ""
        goto_streamed(world.page, admin_url(world, href))
    expect(row).to_have_count(1, timeout=timeouts.NAVIGATION)
    return page, row


@given("a seller has sent a document for verification")
def seller_with_document(world: World) -> None:
    token, _ = kyc.register(world, "seller")
    service = VerificationService(token=token)
    submission_id, _, _ = kyc.submit_with_uploads(service, 1)
    st.bag(world).update(seller_service=service, submission_id=submission_id)


@given("a verification team member and a voucher team member created through the gateway")
def members(world: World) -> None:
    owner = aud.admin_token(world)
    st.bag(world).update(
        verifier=st.create_member_through_gateway(owner, ["kyc.view", "kyc.decide"]),
        voucher=st.create_member_through_gateway(owner),
    )


@when("the verification member opens the queue of pending documents")
def open_queue(world: World) -> None:
    sign_in_admin_app(world, st.bag(world)["verifier"]["token"])
    AdminKycQueuePage(world.page).open_kyc()


@then("the row of the submission offers no file")
def no_file(world: World) -> None:
    page, row = _find_row(world)
    expect(page.approve_button(row)).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.view_buttons(row)).to_have_count(0)
    expect(page.open_link(row)).to_have_count(0)


@then("the verification member's request for the file answers HTTP 403")
def file_refused(world: World) -> None:
    b = st.bag(world)
    resp = ue.call(
        DOCUMENT_URL, {"submissionId": b["submission_id"], "index": 0}, b["verifier"]["token"]
    )
    assert resp.status_code == 403, f"{resp.status_code} {resp.text[:300]}"


@when("the verification member approves the submission")
def approve(world: World) -> None:
    page, row = _find_row(world)
    page.approve_button(row).click()
    expect(row).to_have_count(0, timeout=timeouts.NAVIGATION)


@then("the seller is verified")
def verified(world: World) -> None:
    service = st.bag(world)["seller_service"]
    assert ue.wait_until(
        lambda: service.get_verification_status().get("status") == "VERIFICATION_STATUS_VERIFIED",
        20,
    ), service.get_verification_status()


@then(parsers.parse('the queue page says "{message}" to the voucher member'))
def refused_page(world: World, message: str) -> None:
    world.context.clear_cookies()
    sign_in_admin_app(world, st.bag(world)["voucher"]["token"])
    goto_streamed(world.page, admin_url(world, "/admin/kyc"))
    expect(world.page.get_by_text(message).first).to_be_visible(timeout=timeouts.NAVIGATION)
