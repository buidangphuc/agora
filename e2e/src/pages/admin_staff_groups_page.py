"""Groups page of the admin app (`/admin/staff/groups`, change staff-groups-voucher-team)."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage


class AdminStaffGroupsPage(BasePage):
    path = "/admin/staff/groups"
    name = "admin staff groups"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return "/admin/staff/groups" in self.page.url

    @property
    def name_input(self) -> Locator:
        return self.page.get_by_label("Tên nhóm")

    @property
    def submit(self) -> Locator:
        return self.page.get_by_role("button", name="Tạo nhóm")

    def permission(self, label: str) -> Locator:
        return self.page.get_by_role("checkbox", name=label)

    def row_of(self, group_name: str) -> Locator:
        return self.page.get_by_role("row").filter(has_text=group_name)

    def create(self, group_name: str, permission_label: str) -> None:
        self.wait_until_interactive(self.submit)
        self.name_input.fill(group_name)
        self.permission(permission_label).check()
        self.submit.click()
