"""Seller order page, returns tab (`/seller/orders/{order_id}?tab=returns`).

Rows are found by the return id (`data-return-id`). Assertions live in the steps.
"""

from __future__ import annotations

import re

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class SellerOrderReturnsPage(BasePage):
    app = "seller"
    path = routes.SELLER_ORDER_RETURNS
    name = "seller order returns"

    @property
    def section(self) -> Locator:
        return self.page.get_by_test_id("seller-returns")

    def row(self, return_id: str) -> Locator:
        return self.page.locator(f'[data-return-id="{return_id}"]').filter(visible=True)

    def status(self, return_id: str) -> Locator:
        return self.row(return_id).get_by_test_id("undo-badge")

    def action(self, return_id: str, name: str) -> Locator:
        """`approve`, `reject`, `refund`, `cash-paid` or `goods-back` button of one return."""
        return self.row(return_id).get_by_test_id(f"undo-action-{name}")

    def dialog_button(self, name: str) -> Locator:
        return self.page.get_by_role("dialog").get_by_role("button", name=name, exact=True)

    @property
    def refund_confirm(self) -> Locator:
        return self.dialog_button("Xác nhận hoàn tiền")

    @property
    def cash_paid_confirm(self) -> Locator:
        return self.dialog_button("Xác nhận đã trả")

    def cash_state(self, return_id: str) -> Locator:
        return self.row(return_id).get_by_test_id("undo-sentence")

    @property
    def error_message(self) -> Locator:
        """The error the page shows (toast or alert) once an action fails."""
        return self.page.get_by_role("alert").filter(has_text=re.compile(r"\S"))

    def click_action(self, return_id: str, name: str) -> None:
        button = self.action(return_id, name)
        button.wait_for(state="visible")
        self.wait_until_interactive(button)
        button.click()

    def reject(self, return_id: str, reason: str) -> None:
        self.click_action(return_id, "reject")
        self.page.get_by_label("Lý do từ chối").select_option(label=reason)
        confirm = self.dialog_button("Xác nhận từ chối")
        self.wait_until_interactive(confirm)
        confirm.click()
        confirm.wait_for(state="detached")

    def record_goods_back(self, return_id: str, title: str, units: int) -> None:
        self.click_action(return_id, "goods-back")
        more = self.page.get_by_role("button", name=f"Tăng số lượng {title}")
        more.wait_for(state="visible")
        self.wait_until_interactive(more)
        for _ in range(units):
            more.click()
        submit = self.page.get_by_test_id("goods-back-submit")
        submit.click()
        submit.wait_for(state="detached")

    def confirm_approve(self) -> None:
        confirm = self.dialog_button("Xác nhận duyệt")
        confirm.wait_for(state="visible")
        self.wait_until_interactive(confirm)
        confirm.click()
        confirm.wait_for(state="detached")

    def confirm_refund(self) -> None:
        self.refund_confirm.wait_for(state="visible")
        self.wait_until_interactive(self.refund_confirm)
        self.refund_confirm.click()

    def confirm_cash_paid(self) -> None:
        self.cash_paid_confirm.wait_for(state="visible")
        self.wait_until_interactive(self.cash_paid_confirm)
        self.cash_paid_confirm.click()

    def is_displayed(self) -> bool:
        return "/seller/orders/" in self.page.url
