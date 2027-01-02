"""Admin review moderation (`/admin/reviews`, change admin-review-moderation).

Locators come from the visible Vietnamese texts the spec fixes; no data-testid is assumed.
Business assertions live in step definitions.
"""

from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage

HIDE = "Ẩn"
DIALOG = "Ẩn đánh giá"
CONFIRM = "Ẩn đánh giá"
REASON_FIELD = "Lý do ẩn"
HIDDEN_TOAST = "Đã ẩn đánh giá."
SHOW = "Hiện lại"
SHOW_DIALOG = "Hiện lại đánh giá"
SHOW_REASON_FIELD = "Lý do hiện lại"
NOTE_FIELD = "Ghi chú"
OTHER = "Khác"
SHOWN_TOAST = "Đã hiện lại đánh giá."
NO_REVIEW = "Không có đánh giá nào."


class AdminReviewsPage(BasePage):
    path = "/admin/reviews"
    name = "admin reviews"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.page.get_by_label("Mã tin đăng").is_visible()

    @property
    def rows(self) -> Locator:
        return self.page.locator("tbody tr").filter(
            has=self.page.get_by_role("button", name=HIDE, exact=True)
        )

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog", name=DIALOG)

    @property
    def hidden_rows(self) -> Locator:
        return self.page.locator("tbody tr").filter(
            has=self.page.get_by_role("button", name=SHOW, exact=True)
        )

    @property
    def show_dialog(self) -> Locator:
        return self.page.get_by_role("dialog", name=SHOW_DIALOG)

    def row(self, comment: str) -> Locator:
        return self.rows.filter(has_text=comment)

    def give_reason(self, dialog: Locator, field: str, note: str) -> None:
        dialog.get_by_label(field).select_option(label=OTHER)
        dialog.get_by_label(NOTE_FIELD).fill(note)

    def press(self, scope: Locator, name: str) -> None:
        button = scope.get_by_role("button", name=name, exact=True).first
        self.wait_until_interactive(button)
        button.click()
