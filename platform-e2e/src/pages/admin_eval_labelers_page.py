from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage


class AdminEvalLabelersPage(BasePage):
    path = "/admin/eval/labelers"
    name = "admin eval labelers"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.username_input.is_visible()

    @property
    def username_input(self) -> Locator:
        return self.page.get_by_label("Tên đăng nhập").or_(self.page.locator("#username")).first

    @property
    def submit(self) -> Locator:
        return self.page.get_by_role("button", name="Tạo tài khoản")

    @property
    def copy_button(self) -> Locator:
        return self.page.get_by_role("button", name="Sao chép")

    @property
    def one_time_password(self) -> Locator:
        return self.page.get_by_test_id("one-time-password")

    def create(self, username: str) -> None:
        self.wait_until_interactive(self.submit)
        self.username_input.fill(username)
        self.submit.click()
