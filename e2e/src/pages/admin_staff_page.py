"""Staff page of the admin app (`/admin/staff`, change staff-groups-voucher-team)."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage


class AdminStaffPage(BasePage):
    path = "/admin/staff"
    name = "admin staff"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return "/admin/staff" in self.page.url

    @property
    def identifier_input(self) -> Locator:
        return self.page.get_by_label("Số điện thoại hoặc email")

    @property
    def display_name_input(self) -> Locator:
        return self.page.get_by_label("Tên hiển thị")

    @property
    def submit(self) -> Locator:
        return self.page.get_by_role("button", name="Thêm nhân viên")

    @property
    def one_time_password(self) -> Locator:
        return self.page.get_by_test_id("one-time-password")

    def group_checkbox(self, group_name: str) -> Locator:
        return self.page.get_by_role("checkbox", name=group_name)

    def create(self, identifier: str, display_name: str, group_name: str) -> None:
        self.wait_until_interactive(self.submit)
        self.identifier_input.fill(identifier)
        self.display_name_input.fill(display_name)
        self.group_checkbox(group_name).check()
        self.submit.click()
