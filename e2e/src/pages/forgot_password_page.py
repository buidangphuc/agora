"""Page that asks for a reset link (`/forgot-password`). Field `#username`.

It shows one confirmation whether or not the account exists.
"""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class ForgotPasswordPage(BasePage):
    path = routes.FORGOT_PASSWORD
    name = "forgot password"

    @property
    def username_input(self) -> Locator:
        return self.page.locator("#username")

    @property
    def submit_button(self) -> Locator:
        return self.page.get_by_role("button", name="Gửi liên kết đặt lại")

    @property
    def confirmation(self) -> Locator:
        return self.page.get_by_text("đã gửi liên kết đặt lại mật khẩu", exact=False)

    def request_link(self, username: str) -> None:
        self.wait_until_interactive(self.submit_button)
        self.username_input.fill(username)
        self.submit_button.click()

    def is_displayed(self) -> bool:
        return self.username_input.is_visible()
