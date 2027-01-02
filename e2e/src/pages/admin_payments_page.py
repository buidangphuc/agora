"""Admin payment lookup (`/admin/payments`, change finance-rights).

Locators come from the visible Vietnamese texts; no data-testid is assumed.
"""

from __future__ import annotations

import re

from playwright.sync_api import Locator, expect

from src.constants import timeouts
from src.core.base_page import BasePage

ORDER_CHOICE = "Mã đơn hàng"
ID_FIELD = "Mã"
LOOK_UP = "Tra cứu"
REFUND = "Hoàn tiền"
GOODS_FIELD = "Tiền hàng (đồng)"
REASON_FIELD = "Lý do"
NOTE_FIELD = "Ghi chú"
OTHER_REASON = "Khác"
CONFIRM_REFUND = "Xác nhận hoàn tiền"
ACCEPTED = "Đã chấp nhận hoàn tiền."
GOODWILL_REASON = "Hoàn tiền thiện chí"
SELLER_BEARS = "Người bán"
NO_ENTRY_TEXT = "Đơn này không có bút toán nào qua ví."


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

    def refund(self, goods: int, reason: str, bearer: str = SELLER_BEARS) -> None:
        opener = self.page.get_by_role("button", name=REFUND, exact=True)
        expect(opener).to_be_visible(timeout=timeouts.NAVIGATION)
        self.wait_until_interactive(opener)
        opener.click()
        self.page.get_by_label(GOODS_FIELD, exact=True).fill(str(goods))
        form = self.page.get_by_role("dialog")
        form.get_by_role("combobox", name=REASON_FIELD).select_option(label=OTHER_REASON)
        form.get_by_role("textbox", name=NOTE_FIELD).fill(reason)
        self.page.get_by_role("dialog").get_by_role("radio", name=bearer, exact=True).check()
        self.page.get_by_role("button", name=REFUND, exact=True).last.click()
        confirm = self.page.get_by_role("button", name=CONFIRM_REFUND, exact=True)
        confirm.click()
        expect(confirm).to_have_count(0, timeout=timeouts.NAVIGATION)
        expect(self.page.get_by_text(ACCEPTED).first).to_be_visible(timeout=timeouts.NAVIGATION)

    def cash_sentence(self, amount: str) -> Locator:
        return self.page.get_by_role("main").get_by_text(
            re.compile(
                rf"Người bán đã nhận \D*{re.escape(amount)}\D* tiền mặt của đơn này\. "
                r"Khoản này không đi qua ví\."
            )
        )
