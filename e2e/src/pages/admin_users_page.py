"""Admin users page (`/admin/users`, change frontend-user-enforcement).

Reads the data-testids the view exposes: `users-search`, `users-row`, `users-status-form`,
`users-flash`. Business assertions live in step definitions.
"""

from __future__ import annotations

from playwright.sync_api import Locator, expect

from src.constants import timeouts
from src.core.base_page import BasePage, wait_streamed

_REASON_VALUES = {
    "policy_violation": "1",
    "fraud": "2",
    "counterfeit": "3",
    "abuse": "4",
    "scam": "5",
    "spam": "6",
    "other": "7",
}


class AdminUsersPage(BasePage):
    path = "/admin/users"
    name = "admin users"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.page.get_by_role("heading", name="Quản lý người dùng").is_visible()

    @property
    def heading(self) -> Locator:
        return self.page.get_by_role("heading", name="Quản lý người dùng")

    @property
    def search_form(self) -> Locator:
        return self.page.get_by_test_id("users-search")

    @property
    def rows(self) -> Locator:
        return self.page.get_by_test_id("users-row")

    @property
    def table(self) -> Locator:
        return self.page.get_by_role("table")

    def row_of(self, user_id: str) -> Locator:
        return self.rows.filter(has_text=user_id)

    def status_form_of(self, user_id: str) -> Locator:
        return self.row_of(user_id).get_by_test_id("users-status-form")

    def search(self, query: str) -> None:
        form = self.search_form
        self.wait_until_interactive(form.get_by_role("button", name="Tìm"))
        wait_streamed(self.page)
        form.get_by_label("Số điện thoại, email, tên hiển thị hoặc ID").fill(query)
        form.get_by_role("button", name="Tìm").click()

    def submit_status(
        self,
        user_id: str,
        status_label: str,
        reason_code: str,
        until_local: str | None = None,
    ) -> None:
        toggle = self.row_of(user_id).get_by_role("button", name="Đổi trạng thái")
        self.wait_until_interactive(toggle)
        wait_streamed(self.page)
        toggle.click()
        form = self.status_form_of(user_id)
        submit = form.get_by_role("button", name="Cập nhật trạng thái")
        self.wait_until_interactive(submit)
        form.get_by_label("Trạng thái mới").select_option(label=status_label)
        form.get_by_label("Mã lý do").select_option(value=_REASON_VALUES[reason_code])
        if until_local is not None:
            form.get_by_label("Tạm khóa đến").fill(until_local)
        submit.click()
        dialog = self.page.get_by_role("dialog", name="Cập nhật trạng thái")
        dialog.get_by_role("button", name="Xác nhận", exact=True).click()
        expect(dialog).to_be_hidden(timeout=timeouts.NAVIGATION)
        wait_streamed(self.page)
