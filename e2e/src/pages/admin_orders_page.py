"""Order list (`/admin/orders`) and one order (`/admin/orders/[orderId]`), change order-team-rights."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage

SELLER_FIELD = "Mã người bán"
FILTER = "Lọc"
SHIP = "Bàn giao vận chuyển"


class AdminOrdersPage(BasePage):
    path = "/admin/orders"
    name = "admin orders"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return "/admin/orders" in self.page.url

    def filter_by_seller(self, seller_id: str) -> None:
        apply = self.page.get_by_role("button", name=FILTER, exact=True)
        self.wait_until_interactive(apply)
        self.page.get_by_label(SELLER_FIELD).fill(seller_id)
        apply.click()

    def order_link(self, order_id: str) -> Locator:
        return self.page.locator(f'a[href$="/admin/orders/{order_id}"]').first

    @property
    def ship_button(self) -> Locator:
        return self.page.get_by_role("button", name=SHIP, exact=True)

    def ship(self) -> None:
        self.wait_until_interactive(self.ship_button)
        self.ship_button.click()
        self.page.get_by_role("button", name="Xác nhận bàn giao").click()
