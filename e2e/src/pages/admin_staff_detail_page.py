"""Page of one person (`/admin/staff/[userId]`, change staff-management)."""

from __future__ import annotations

import re

from playwright.sync_api import Locator

from src.core.base_page import BasePage

_CONFIRM = re.compile(r"^xác nhận", re.I)


class AdminStaffDetailPage(BasePage):
    path = "/admin/staff"
    name = "admin staff detail"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return "/admin/staff/" in self.page.url

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog").filter(
            has_not_text=re.compile("Cookie preferences|Tùy chọn cookie")
        )

    @property
    def one_time_password(self) -> Locator:
        return self.page.get_by_test_id("one-time-password")

    def _confirmed(self, button_name: str) -> None:
        button = self.page.get_by_role("button", name=button_name)
        self.wait_until_interactive(button)
        button.click()
        self.dialog.first.get_by_role("button", name=_CONFIRM).click()

    def end_employment(self) -> None:
        self._confirmed("Cho nghỉ việc")

    def reset_password(self) -> None:
        self._confirmed("Cấp mật khẩu mới")
