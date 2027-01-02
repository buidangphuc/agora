"""Admin KYC queue (`/admin/kyc`, changes admin-kyc-queue and kyc-user-rights).

Locators come from the visible Vietnamese texts the spec fixes; no data-testid is assumed.
Business assertions live in step definitions.
"""

from __future__ import annotations

from urllib.parse import urlencode

from playwright.sync_api import Locator, expect

from src.constants import timeouts
from src.core.base_page import BasePage

NEXT_LINK = "Trang sau"
EMPTY_TEXT = "Không có hồ sơ nào đang chờ duyệt."
OPEN_LINK = "Mở tài liệu"
APPROVE = "Duyệt"
REJECT = "Từ chối"


class AdminKycQueuePage(BasePage):
    path = "/admin/kyc"
    name = "admin kyc queue"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.table.or_(self.page.get_by_text(EMPTY_TEXT)).first.is_visible()

    def kyc_url(self, **params: str) -> str:
        query = urlencode(params)
        return f"{self.app_base_url()}{self.path}" + (f"?{query}" if query else "")

    def open_kyc(self, **params: str) -> None:
        self.page.goto(self.kyc_url(**params), wait_until="domcontentloaded")

    @property
    def table(self) -> Locator:
        return self.page.get_by_role("table")

    def row(self, submission_id: str) -> Locator:
        return self.page.get_by_role("row").filter(has_text=submission_id)

    @property
    def next_link(self) -> Locator:
        return self.page.get_by_role("link", name=NEXT_LINK)

    def view_button(self, row: Locator, n: int) -> Locator:
        return row.get_by_role("button", name=f"Xem tài liệu {n}", exact=True)

    def view_buttons(self, row: Locator) -> Locator:
        return row.get_by_role("button", name="Xem tài liệu")

    def open_link(self, row: Locator) -> Locator:
        return row.get_by_role("link", name=OPEN_LINK)

    def approve_button(self, row: Locator) -> Locator:
        return row.get_by_role("button", name=APPROVE, exact=True)

    def approve(self, row: Locator) -> None:
        expect(self.approve_button(row)).to_be_visible(timeout=timeouts.NAVIGATION)
        for n in range(1, self.view_buttons(row).count() + 1):
            button = self.view_button(row, n)
            self.wait_until_interactive(button)
            button.click()
            shown = row.get_by_role("img", name=f"Tài liệu {n}").or_(
                row.get_by_title(f"Tài liệu {n}")
            )
            expect(shown).to_be_visible(timeout=timeouts.NAVIGATION)
        expect(self.approve_button(row)).to_be_enabled(timeout=timeouts.NAVIGATION)
        self.wait_until_interactive(self.approve_button(row))
        self.approve_button(row).click()
        self.dialog.get_by_role("button", name="Xác nhận duyệt").click()

    def reject_button(self, row: Locator) -> Locator:
        return row.get_by_role("button", name=REJECT, exact=True)

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog")

    def pick_reason(self, label: str) -> None:
        radio = self.dialog.get_by_role("radio", name=label)
        if radio.count():
            radio.first.check()
            return
        self.dialog.get_by_role("combobox").first.select_option(label=label)
