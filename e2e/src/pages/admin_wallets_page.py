"""Admin wallet of one seller (`/admin/wallets`, change seller-money-in-admin-app)."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage

LEDGER_TABLE = "Lịch sử giao dịch"
SALE_LABEL = "Thanh toán đơn hàng"
CORRECT = "Sửa dòng này"
TAKE = "Trừ khỏi ví"
AMOUNT_FIELD = "Số tiền (đồng)"
REVIEW = "Tiếp tục"
CONFIRM_CORRECTION = "Xác nhận điều chỉnh"
BOOKED_TOAST = "Đã ghi điều chỉnh."


class AdminWalletsPage(BasePage):
    path = "/admin/wallets"
    name = "admin wallets"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.ledger.is_visible()

    def open(self, seller_id: str) -> None:
        self.page.goto(
            f"{self.app_base_url()}{self.path}?seller={seller_id}", wait_until="domcontentloaded"
        )

    @property
    def ledger(self) -> Locator:
        return self.page.get_by_role("table", name=LEDGER_TABLE)

    @property
    def sale_line(self) -> Locator:
        return self.ledger.locator("tbody tr").filter(has_text=SALE_LABEL).first

    @property
    def dialog(self) -> Locator:
        return self.page.get_by_role("dialog")

    def press(self, scope: Locator, name: str) -> None:
        button = scope.get_by_role("button", name=name, exact=True).first
        self.wait_until_interactive(button)
        button.click()
