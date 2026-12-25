"""Page behind the link of the reset mail (`/reset-password#token=...`). Field `#new-password`.

The token is in the fragment, which the page removes.
"""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class ResetPasswordPage(BasePage):
    path = routes.RESET_PASSWORD
    name = "reset password"

    def open_link(self, token: str) -> None:
        self.goto(f"{self.url()}#token={token}")

    @property
    def password_input(self) -> Locator:
        return self.page.locator("#new-password")

    @property
    def submit_button(self) -> Locator:
        return self.page.get_by_role("button", name="Đặt mật khẩu mới")

    def set_password(self, password: str) -> None:
        self.wait_until_interactive(self.submit_button)
        self.password_input.fill(password)
        self.submit_button.click()

    def is_displayed(self) -> bool:
        return self.password_input.is_visible()
