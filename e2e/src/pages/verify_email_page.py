"""Page behind the link of the confirmation mail (`/verify-email#token=...`).

The token is in the fragment, which the page removes; the address is confirmed only by the button.
"""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class VerifyEmailPage(BasePage):
    path = routes.VERIFY_EMAIL
    name = "verify email"

    def open_link(self, token: str) -> None:
        self.goto(f"{self.url()}#token={token}")

    @property
    def confirm_button(self) -> Locator:
        return self.page.get_by_role("button", name="Xác nhận email")

    @property
    def success_message(self) -> Locator:
        return self.page.get_by_text("Email đã được xác nhận")

    def confirm(self) -> None:
        self.wait_until_interactive(self.confirm_button)
        self.confirm_button.click()

    def is_displayed(self) -> bool:
        return self.confirm_button.is_visible()
