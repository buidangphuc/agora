"""Seller KYC UI (change seller-kyc-ui): /seller/verification, wallet payout notice, shop badge.

KYC state is reached only through the real RPCs (`flows.kyc_flow`: SubmitKyc and an admin ReviewKyc);
submissions are read back through ListKycSubmissions and GetVerificationStatus. Faults are real
container stops (verification, the document storage), restored by world cleanups.
"""

from __future__ import annotations

import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services.verification_service import VerificationService
from src.constants import PageName, timeouts
from src.pages import SellerVerificationPage, SellerWalletPage
from tests.e2e.flows import kyc_flow as k
from tests.e2e.support import kyc_documents_support as kyc
from tests.e2e.support import plp_stack
from tests.e2e.support import seller_kyc_ui_support as sup
from tests.e2e.support.world import World

VERIFICATION_PATH = "/seller/verification"
DESKTOP = {"width": 1280, "height": 720}
NOTICE = "Cần xác minh danh tính để rút tiền"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("skui", {"puts": [], "posts": [], "files": []})


def _token(world: World) -> str:
    seller = world.state.seeded_seller
    assert seller and seller.token, "scenario must be tagged @needsSeller"
    return seller.token


def _seller_id(world: World) -> str:
    return kyc.jwt_sub(_token(world))


def _page(world: World) -> SellerVerificationPage:
    return world.get_page(PageName.SELLER_VERIFICATION)  # type: ignore[return-value]


def _wallet(world: World) -> SellerWalletPage:
    return world.get_page(PageName.SELLER_WALLET)  # type: ignore[return-value]


def _record_requests(world: World) -> None:
    x = _x(world)
    if x.get("recording"):
        return
    x["recording"] = True
    seller_host = world.settings.seller_base_url.rstrip("/")

    def on_request(request) -> None:  # noqa: ANN001
        if request.method == "PUT":
            body = request.post_data_buffer or b""
            x["puts"].append(
                {
                    "url": request.url,
                    "type": request.headers.get("content-type", ""),
                    "length": request.headers.get("content-length"),
                    "size": len(body),
                }
            )
        elif request.method == "POST" and request.url.startswith(seller_host):
            x["posts"].append(request.post_data_buffer or b"")

    world.page.on("request", on_request)


def _open_verification(world: World) -> None:
    world.page.set_viewport_size(DESKTOP)
    _record_requests(world)
    world.navigate_to(PageName.SELLER_VERIFICATION)


def _find_submission(user_id: str) -> dict | None:
    svc = VerificationService(token=k.admin_token())
    cursor: str | None = None
    for _ in range(500):
        resp = svc.list_kyc_submissions_response("PENDING", 100, cursor)
        assert resp.status_code == 200, f"ListKycSubmissions: {resp.status_code} {resp.text}"
        data = resp.json()
        for sub in data.get("submissions", []):
            if sub.get("userId") == user_id:
                return sub
        cursor = (data.get("page") or {}).get("nextCursor") or None
        if not cursor:
            return None
    raise AssertionError("ListKycSubmissions paging did not terminate")


# ── Givens: KYC state through the real RPCs ──────────────────────────────
@given("the seller has no KYC submission")
def seller_no_submission(world: World) -> None:
    assert k.status_of(_token(world)) == k.NOT_SUBMITTED


@given("the seller was approved by an admin through ReviewKyc")
def seller_approved(world: World) -> None:
    k.verify_seller(_token(world))


@given("another seller was approved by an admin through ReviewKyc")
def other_seller_approved(world: World) -> None:
    token, _ = kyc.register(world, "seller")
    k.verify_seller(token)


# ── Whens ────────────────────────────────────────────────────────────────
@when("the seller opens the verification page")
def seller_opens_verification(world: World) -> None:
    _open_verification(world)


def _select(world: World, files: list[dict]) -> None:
    x = _x(world)
    x["files"] = files
    page = _page(world)
    expect(page.file_inputs.first).to_be_attached(timeout=timeouts.NAVIGATION)
    page.wait_until_interactive(page.file_inputs.first)
    page.file_inputs.first.set_input_files(files)


def _marker(world: World) -> bytes:
    x = _x(world)
    return x.setdefault("marker", sup.new_marker())


@when(
    parsers.re(
        r"the seller selects (?P<n>\d+) valid files?, ticks the consent checkbox "
        r'and presses "(?P<label>[^"]+)"'
    )
)
def select_consent_submit(world: World, n: str, label: str) -> None:
    _select(world, sup.valid_files(int(n), _marker(world)))
    page = _page(world)
    page.consent_checkbox.check()
    expect(page.submit_button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.page.get_by_role("button", name=label).click()


# ── Thens: status page ───────────────────────────────────────────────────
@then(parsers.parse('the verification page shows "{label}" and the upload form'))
def shows_label_and_form(world: World, label: str) -> None:
    page = _page(world)
    expect(page.text(label).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.file_inputs.first).to_be_attached()
    expect(page.submit_button).to_be_visible()


@then("the verification page shows only the signed-in seller's own status")
def shows_own_status(world: World) -> None:
    page = _page(world)
    expect(page.text("Chưa gửi hồ sơ").first).to_be_visible(timeout=timeouts.NAVIGATION)
    for other in ("Đã xác minh", "Đang chờ duyệt", "Bị từ chối"):
        expect(page.page.get_by_role("main").get_by_text(other, exact=True)).to_have_count(0)


@then(parsers.parse('the verification page shows "{label}" and renders 0 file inputs'))
def shows_label_no_inputs(world: World, label: str) -> None:
    page = _page(world)
    expect(page.page.get_by_role("main").get_by_text(label).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(page.file_inputs).to_have_count(0)


# ── Thens: upload form ───────────────────────────────────────────────────
@then("the browser sent 3 uploads with the matching Content-Type and Content-Length")
def three_uploads(world: World) -> None:
    x = _x(world)
    page = _page(world)
    expect(page.text("Đang chờ duyệt").first).to_be_visible(timeout=timeouts.NAVIGATION)
    puts = x["puts"]
    assert len(puts) == 3, puts
    expected = sorted((f["mimeType"], len(f["buffer"])) for f in x["files"])
    got = sorted((p["type"].split(";")[0], p["size"]) for p in puts)
    assert got == expected, (got, expected)
    for p in puts:
        assert p["length"] in (None, str(p["size"])), p


@then("the seller's KYC submission holds 3 documents")
def holds_three_documents(world: World) -> None:
    sub = kyc.poll(
        lambda: _find_submission(_seller_id(world)), 20, "the seller's PENDING submission", 1.0
    )
    assert sub.get("documentCount") == 3, sub


@then("the seller has no KYC submission")
def still_no_submission(world: World) -> None:
    assert kyc.count("kyc_submissions", _seller_id(world)) == 0
    assert k.status_of(_token(world)) == k.NOT_SUBMITTED


# ── Wallet ───────────────────────────────────────────────────────────────
def _verification_link(scope) -> object:  # noqa: ANN001
    return scope.locator(f'a[href="{VERIFICATION_PATH}"]')


@then("the wallet shows no verification notice")
def wallet_no_notice(world: World) -> None:
    page = _wallet(world)
    expect(page.balance_label).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.page.get_by_text(NOTICE)).to_have_count(0)


@when("the seller opens the payout dialog")
def open_payout_dialog(world: World) -> None:
    page = _wallet(world)
    expect(page.payout_button).to_be_enabled(timeout=timeouts.NAVIGATION)
    page.wait_until_interactive(page.payout_button)
    page.payout_button.click()
    expect(page.confirm_dialog).to_be_visible(timeout=timeouts.DEFAULT)


@when("the seller confirms a payout of the offered amount")
def confirm_payout(world: World) -> None:
    page = _wallet(world)
    seller = world.state.seeded_seller
    world.service_factory.set_token(seller.token)
    _x(world)["balance_before"] = int(world.service_factory.payment.wallet_balance())
    if not page.confirm_dialog.is_visible():
        open_payout_dialog(world)
    amount = page.confirm_dialog.get_by_label("Số tiền", exact=False)
    if not amount.input_value().strip():
        amount.fill(str(_x(world)["balance_before"]))
    page.fill_bank_details()
    time.sleep(plp_stack.require_hold_wait() + 4)
    page.confirm_payout.click()


@then(parsers.parse('the payout dialog shows "{text}" with a link to "{href}"'))
def dialog_message_link(world: World, text: str, href: str) -> None:
    dialog = _wallet(world).confirm_dialog
    expect(dialog.get_by_text(text).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(_verification_link(dialog).first).to_be_visible()


@then(parsers.parse('the payout dialog does not show "{text}"'))
def dialog_no_message(world: World, text: str) -> None:
    expect(_wallet(world).confirm_dialog.get_by_text(text)).to_have_count(0)


@then("the seller's ledger balance is unchanged")
def ledger_unchanged(world: World) -> None:
    world.service_factory.set_token(world.state.seeded_seller.token)
    assert int(world.service_factory.payment.wallet_balance()) == _x(world)["balance_before"]


@then(parsers.parse('the toast "{text}" is shown'))
def toast_shown(world: World, text: str) -> None:
    expect(_wallet(world).page.get_by_text(text, exact=True)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


# ── Buyer app and shop page ──────────────────────────────────────────────


@then(parsers.parse("the response status is {code:d}"))
def response_status(world: World, code: int) -> None:
    assert _x(world)["status"] == code, _x(world)["status"]


@when("an anonymous visitor opens the shop page of the seller")
def anon_opens_shop(world: World) -> None:
    resp = world.page.goto(
        f"{world.settings.base_url.rstrip('/')}/shop/{_seller_id(world)}",
        wait_until="domcontentloaded",
    )
    _x(world)["status"] = resp.status if resp else 0
    expect(world.page.locator("h1").first).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse('the shop page contains exactly 1 "{label}" badge'))
def one_badge(world: World, label: str) -> None:
    expect(world.page.get_by_text(label, exact=True)).to_have_count(1, timeout=timeouts.NAVIGATION)
