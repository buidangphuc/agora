"""Admin payout queue (`/admin/payouts`, change admin-payout-queue).

Locators come from the visible Vietnamese texts the spec fixes; no data-testid is assumed.
Business assertions live in step definitions.
"""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import timeouts
from src.core.base_page import BasePage

NEXT_LINK = "Trang sau"
EMPTY_TEXT = "Không có yêu cầu rút tiền nào."
APPROVE = "Duyệt"
CONFIRM_APPROVE = "Xác nhận duyệt"
PAID = "Đã chuyển tiền"
TRANSFER_CODE = "Mã chuyển khoản"
CONFIRM_PAID = "Xác nhận đã chuyển tiền"
RETURNED = "Ngân hàng trả lại tiền"
CONFIRM_RETURNED = "Xác nhận tiền đã trở lại"
REJECT = "Từ chối"
CONFIRM_REJECT = "Xác nhận từ chối"
APPROVED_TOAST = "Đã duyệt yêu cầu rút tiền."
PAID_TOAST = "Đã ghi nhận chuyển tiền."
RETURNED_TOAST = "Đã ghi nhận ngân hàng trả lại tiền."
REJECTED_TOAST = "Đã từ chối yêu cầu rút tiền."
SEARCH_LABEL = "Tìm theo mã chuyển khoản"
SEARCH_BUTTON = "Tìm"
SEARCH_TABLE = "Kết quả tìm"
MONEY_IS_BACK_TEXT = "Khoản này đã được ghi là không thành công. Tiền đã trở lại ví người bán"
MAX_PAGES = 50
BANNED_BADGE = "Người bán bị khóa"
BANNED_DIALOG_TEXT = "Tài khoản người bán đã bị khóa"
CONFIRM_RELEASE = "Giải ngân cho người bị khóa"


class AdminPayoutsPage(BasePage):
    path = "/admin/payouts"
    name = "admin payouts"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.content_or_empty.is_visible()

    def open(self, status: str = "") -> None:
        query = f"?status={status}" if status else ""
        self.page.goto(f"{self.app_base_url()}{self.path}{query}", wait_until="domcontentloaded")

    @property
    def table(self) -> Locator:
        return self.page.get_by_role("table")

    @property
    def content_or_empty(self) -> Locator:
        return self.table.or_(self.page.get_by_text(EMPTY_TEXT)).first

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog").filter(
            has=self.page.get_by_role("button", name="Hủy", exact=True)
        )

    def row(self, account_name: str) -> Locator:
        return self.page.locator("tbody tr").filter(has_text=account_name)

    def find_row(self, account_name: str) -> Locator:
        """The row of `account_name`, following "Trang sau" links."""
        for _ in range(MAX_PAGES):
            self.content_or_empty.wait_for(state="visible", timeout=timeouts.NAVIGATION)
            if self.row(account_name).count():
                return self.row(account_name).first
            following = self.page.get_by_role("link", name=NEXT_LINK)
            if not following.count():
                break
            href = following.first.get_attribute("href") or ""
            following.first.click()
            self.page.wait_for_url(lambda url, h=href: url.endswith(h))
        raise AssertionError(f"the payout of {account_name!r} is not listed")

    def find_by_code(self, code: str, account_name: str) -> Locator:
        self.page.get_by_label(SEARCH_LABEL).fill(code)
        self.press(self.page.locator("form"), SEARCH_BUTTON)
        found = self.page.get_by_role("table", name=SEARCH_TABLE)
        row = found.locator("tbody tr").filter(has_text=account_name)
        row.wait_for(state="visible", timeout=timeouts.NAVIGATION)
        return row

    def press(self, scope: Locator, name: str) -> None:
        button = scope.get_by_role("button", name=name, exact=True).first
        self.wait_until_interactive(button)
        button.click()

    def choose_reason(self, reason: str) -> None:
        self.dialog.get_by_role("radio", name=reason, exact=True).check()
