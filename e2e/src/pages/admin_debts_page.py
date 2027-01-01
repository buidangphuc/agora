"""Debts of sellers (`/admin/debts`, change seller-money-in-admin-app)."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import timeouts
from src.core.base_page import BasePage

NEXT_LINK = "Trang sau"
EMPTY_TEXT = "Không có người bán nào đang nợ."
WRITE_OFF = "Xóa nợ"
AMOUNT_FIELD = "Số tiền (đồng)"
REVIEW = "Tiếp tục"
CONFIRM_WRITE_OFF = "Xác nhận xóa nợ"
OPEN_PAYOUTS = "Có yêu cầu rút tiền chưa xong"
MAX_PAGES = 50


class AdminDebtsPage(BasePage):
    path = "/admin/debts"
    name = "admin debts"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.content_or_empty.is_visible()

    def open(self) -> None:
        self.page.goto(f"{self.app_base_url()}{self.path}", wait_until="domcontentloaded")

    @property
    def content_or_empty(self) -> Locator:
        return self.page.get_by_role("table").or_(self.page.get_by_text(EMPTY_TEXT)).first

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog")

    def row(self, seller_id: str) -> Locator:
        return self.page.locator("tbody tr").filter(has_text=seller_id)

    def find_row(self, seller_id: str) -> Locator:
        for _ in range(MAX_PAGES):
            self.content_or_empty.wait_for(state="visible", timeout=timeouts.NAVIGATION)
            if self.row(seller_id).count():
                return self.row(seller_id).first
            following = self.page.get_by_role("link", name=NEXT_LINK)
            if not following.count():
                break
            href = following.first.get_attribute("href") or ""
            following.first.click()
            self.page.wait_for_url(lambda url, h=href: url.endswith(h))
        raise AssertionError(f"the debt of {seller_id!r} is not listed")

    def press(self, scope: Locator, name: str) -> None:
        button = scope.get_by_role("button", name=name, exact=True).first
        self.wait_until_interactive(button)
        button.click()
