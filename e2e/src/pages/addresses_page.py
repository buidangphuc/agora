"""Delivery addresses (`/account/addresses`) with an add-address modal."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class AddressesPage(BasePage):
    path = routes.ACCOUNT_ADDRESSES
    name = "addresses"

    @property
    def add_button(self) -> Locator:
        return self.page.get_by_role("button", name="Thêm địa chỉ").first

    @property
    def save_button(self) -> Locator:
        return self.page.get_by_role("button", name="Thêm mới")

    def is_displayed(self) -> bool:
        return "/account/addresses" in self.page.url

    def address_by_recipient(self, name: str) -> Locator:
        return self.page.get_by_text(name, exact=False)

    def add_address(self, recipient: str, phone: str) -> None:
        # The opener is server-rendered; a click before hydration is dropped.
        self.wait_until_interactive(self.add_button)
        self.add_button.click()
        self.page.fill('input[name="recipientName"]', recipient)
        self.page.fill('input[name="phone"]', phone)
        self.page.fill('input[name="street"]', "123 Đường Test")
        self._choose_unit("Tỉnh / Thành phố", "ho chi minh", "Hồ Chí Minh")
        self._choose_unit("Phường / Xã", "sai gon", "Phường Sài Gòn")
        self.save_button.click()

    def _choose_unit(self, field: str, typed: str, option: str) -> None:
        self.page.get_by_role("combobox", name=field, exact=True).fill(typed)
        self.page.get_by_role("option", name=option, exact=True).click()

    # ── Card list, delete confirmation (ui-phase-account) ────────────────

    @property
    def confirm_dialog(self) -> Locator:
        return self.page.get_by_role("dialog", name="Xóa địa chỉ?")

    @property
    def confirm_delete_button(self) -> Locator:
        return self.confirm_dialog.get_by_role("button", name="Xóa địa chỉ")
