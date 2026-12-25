from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage


class ChangePasswordPage(BasePage):
    path = "/change-password"
    name = "change password"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return "/change-password" in self.page.url

    @property
    def old_password(self) -> Locator:
        return (
            self.page.get_by_label("Mật khẩu hiện tại").or_(self.page.locator("#oldPassword")).first
        )

    @property
    def new_password(self) -> Locator:
        return (
            self.page.get_by_label("Mật khẩu mới", exact=True)
            .or_(self.page.locator("#newPassword"))
            .first
        )

    @property
    def confirm_password(self) -> Locator:
        return (
            self.page.get_by_label("Xác nhận mật khẩu mới")
            .or_(self.page.locator("#confirmPassword"))
            .first
        )

    @property
    def submit(self) -> Locator:
        return self.page.get_by_role("button", name="Đổi mật khẩu")

    def change(self, old: str, new: str) -> None:
        self.wait_until_interactive(self.submit)
        self.old_password.fill(old)
        self.new_password.fill(new)
        self.confirm_password.fill(new)
        self.submit.click()
