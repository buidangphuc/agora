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
COMPLETE = "Hoàn tất"
REJECT = "Từ chối"
CONFIRM_COMPLETE = "Xác nhận đã chuyển tiền"
CONFIRM_REJECT = "Xác nhận từ chối"
REASON_FIELD = "Lý do từ chối"
COMPLETED_TOAST = "Đã hoàn tất yêu cầu rút tiền."
REJECTED_TOAST = "Đã từ chối yêu cầu rút tiền."
MAX_PAGES = 50
BANNED_BADGE = "Người bán bị khoá"
BANNED_DIALOG_TEXT = "Tài khoản người bán đã bị khoá"
CONFIRM_RELEASE = "Giải ngân cho người bị khoá"


class AdminPayoutsPage(BasePage):
    path = "/admin/payouts"
    name = "admin payouts"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.content_or_empty.is_visible()

    def open(self) -> None:
        self.page.goto(f"{self.app_base_url()}{self.path}", wait_until="domcontentloaded")

    @property
    def table(self) -> Locator:
        return self.page.get_by_role("table")

    @property
    def content_or_empty(self) -> Locator:
        return self.table.or_(self.page.get_by_text(EMPTY_TEXT)).first

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog").filter(
            has=self.page.get_by_role("button", name="Huỷ", exact=True)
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

    def press(self, scope: Locator, name: str) -> None:
        button = scope.get_by_role("button", name=name, exact=True).first
        self.wait_until_interactive(button)
        button.click()
