"""Seller Orders Table List (`/seller/orders`): status Tabs, search, Table, Pagination."""

from __future__ import annotations

import re

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class SellerOrdersPage(BasePage):
    app = "seller"
    path = routes.SELLER_ORDERS
    name = "seller orders"

    @property
    def tabs(self) -> Locator:
        return self.page.get_by_role("navigation", name="Tabs")

    def tab(self, label: str) -> Locator:
        """A status tab link (its accessible name carries the count, so match by prefix)."""
        return self.tabs.get_by_role("link", name=label)

    @property
    def active_tab(self) -> Locator:
        return self.tabs.locator('a[aria-current="page"]')

    @property
    def orders_table(self) -> Locator:
        return self.page.locator("table").first

    @property
    def search_box(self) -> Locator:
        return self.page.get_by_role("searchbox", name="Tìm đơn hàng")

    @property
    def pagination(self) -> Locator:
        return self.page.get_by_role("navigation", name="Phân trang")

    @property
    def detail_links(self) -> Locator:
        return self.page.get_by_role("link", name="Chi tiết")

    def row(self, order_id: str) -> Locator:
        return self.page.get_by_role("row").filter(
            has=self.page.get_by_role("link", name=f"#{order_id[:8]}", exact=True)
        )

    def ship_button(self, order_id: str) -> Locator:
        return self.row(order_id).get_by_role("button", name="Giao cho Chuồn Chuồn", exact=True)

    @property
    def confirm_dialog(self) -> Locator:
        return self.page.get_by_role("dialog")

    @property
    def confirm_ship(self) -> Locator:
        return self.confirm_dialog.get_by_role("button", name="Xác nhận bàn giao")

    @property
    def shipped_toast(self) -> Locator:
        return self.page.get_by_role("status").filter(has_text=re.compile(r"CC[0-9]{10}"))

    def is_displayed(self) -> bool:
        return "/seller/orders" in self.page.url
