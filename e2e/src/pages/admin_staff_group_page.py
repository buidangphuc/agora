"""Page of one group (`/admin/staff/groups/[groupId]`, change staff-management)."""

from __future__ import annotations

import re

from playwright.sync_api import Locator

from src.core.base_page import BasePage

_CONFIRM = re.compile(r"^xác nhận", re.I)


class AdminStaffGroupPage(BasePage):
    path = "/admin/staff/groups"
    name = "admin staff group"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return "/admin/staff/groups/" in self.page.url

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog").filter(
            has_not_text=re.compile("Cookie preferences|Tùy chọn cookie")
        )

    @property
    def save(self) -> Locator:
        return self.page.get_by_role("button", name="Lưu thay đổi")

    def permission(self, label: str) -> Locator:
        return self.page.get_by_role("checkbox", name=label)

    def remove_permission(self, label: str) -> None:
        self.wait_until_interactive(self.save)
        self.permission(label).uncheck()
        self.save.click()
        self.dialog.first.get_by_role("button", name=_CONFIRM).click()
