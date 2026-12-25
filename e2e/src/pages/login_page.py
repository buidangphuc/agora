"""Login page (`/login`). Form fields `#identifier`, `#password`; submit "Đăng nhập"."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage, wait_streamed


class LoginPage(BasePage):
    path = routes.LOGIN
    name = "login"

    @property
    def identifier_input(self) -> Locator:
        return self.page.locator("#identifier")

    @property
    def password_input(self) -> Locator:
        return self.page.locator("#password")

    @property
    def submit_button(self) -> Locator:
        return self.page.get_by_role("button", name="Đăng nhập")

    @property
    def forgot_password_link(self) -> Locator:
        return self.page.get_by_role("link", name="Quên mật khẩu?")

    @property
    def error_message(self) -> Locator:
        # Server-action error text rendered in a red <p>.
        return self.page.get_by_text("không chính xác", exact=False)

    @property
    def error_alert(self) -> Locator:
        """The inline error Alert. Filtered by text because Next's route announcer is also role=alert."""
        return self.page.get_by_role("alert").filter(has_text="không chính xác")

    def is_displayed(self) -> bool:
        return self.identifier_input.is_visible()

    def login(self, username: str, password: str) -> None:
        wait_streamed(self.page)
        # Wait for hydration: a fill or submit before it is lost or posts natively.
        self.wait_until_interactive(self.submit_button)
        self.identifier_input.fill(username)
        self.password_input.fill(password)
        self.submit_button.click()
