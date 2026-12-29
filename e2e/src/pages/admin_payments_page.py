"""Admin payment lookup (`/admin/payments`, change finance-rights).

Locators come from the visible Vietnamese texts; no data-testid is assumed.
"""

from __future__ import annotations

from playwright.sync_api import Locator, expect

from src.constants import timeouts
from src.core.base_page import BasePage

ORDER_CHOICE = "Mã đơn hàng"
ID_FIELD = "Mã"
LOOK_UP = "Tra cứu"
REFUND = "Hoàn tiền"
AMOUNT_FIELD = "Số tiền"
REASON_FIELD = "Lý do"
CONFIRM_REFUND = "Xác nhận hoàn tiền"


class AdminPaymentsPage(BasePage):
    path = "/admin/payments"
    name = "admin payments"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.look_up_button.is_visible()

    def open(self) -> None:
        self.page.goto(f"{self.app_base_url()}{self.path}", wait_until="domcontentloaded")

    @property
    def look_up_button(self) -> Locator:
        return self.page.get_by_role("button", name=LOOK_UP, exact=True)

    def look_up_order(self, order_id: str) -> None:
        self.wait_until_interactive(self.look_up_button)
        self.page.get_by_label(ORDER_CHOICE, exact=True).check()
        self.page.get_by_label(ID_FIELD, exact=True).fill(order_id)
        self.look_up_button.click()

    def refund(self, amount: int, reason: str) -> None:
        opener = self.page.get_by_role("button", name=REFUND, exact=True)
        expect(opener).to_be_visible(timeout=timeouts.NAVIGATION)
        self.wait_until_interactive(opener)
        opener.click()
        self.page.get_by_label(AMOUNT_FIELD, exact=False).fill(str(amount))
        self.page.get_by_label(REASON_FIELD, exact=False).fill(reason)
        self.page.get_by_role("button", name=REFUND, exact=True).last.click()
        confirm = self.page.get_by_role("button", name=CONFIRM_REFUND, exact=True)
        confirm.click()
        expect(confirm).to_have_count(0, timeout=timeouts.NAVIGATION)
