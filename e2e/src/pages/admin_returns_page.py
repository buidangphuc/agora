"""Queue of returns (`/admin/returns`, change order-team-rights)."""

from __future__ import annotations

import re

from playwright.sync_api import Locator

from src.core.base_page import BasePage

SELLER_FIELD = "Mã người bán"
FILTER = "Lọc"
APPROVE = "Duyệt"
_CONFIRM = re.compile(r"^xác nhận", re.I)


class AdminReturnsPage(BasePage):
    path = "/admin/returns"
    name = "admin returns"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return "/admin/returns" in self.page.url

    def filter_by_seller(self, seller_id: str) -> None:
        apply = self.page.get_by_role("button", name=FILTER, exact=True)
        self.wait_until_interactive(apply)
        self.page.get_by_label(SELLER_FIELD).fill(seller_id)
        apply.click()

    def row(self, order_id: str) -> Locator:
        return self.page.locator("tbody tr").filter(has_text=f"#{order_id[:8]}")

    def approve_button(self, order_id: str) -> Locator:
        return self.row(order_id).get_by_role("button", name=APPROVE, exact=True)

    def approve(self, order_id: str) -> None:
        button = self.approve_button(order_id)
        self.wait_until_interactive(button)
        button.click()
        dialog = self.page.get_by_role("dialog").filter(
            has=self.page.get_by_role("button", name=_CONFIRM)
        )
        dialog.get_by_role("button", name=_CONFIRM).click()
