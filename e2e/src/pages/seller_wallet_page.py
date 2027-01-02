"""Seller wallet (`/seller/wallet`): balance Statistic, payout confirm Modal, ledger."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class SellerWalletPage(BasePage):
    app = "seller"
    path = routes.SELLER_WALLET
    name = "seller wallet"

    @property
    def payout_button(self) -> Locator:
        return self.page.get_by_role("button", name="Rút tiền", exact=True)

    @property
    def zero_balance_hint(self) -> Locator:
        return self.page.get_by_text("Chưa có số tiền có thể rút.", exact=True)

    @property
    def confirm_dialog(self) -> Locator:
        return self.page.get_by_role("dialog")

    @property
    def confirm_payout(self) -> Locator:
        return self.confirm_dialog.get_by_role("button", name="Xác nhận rút tiền")

    def fill_bank_details(
        self,
        account_number: str = "0123456789",
        account_name: str = "NGUYEN VAN BAN",
        bank_code: str = "VCB",
    ) -> None:
        dialog = self.confirm_dialog
        another = dialog.get_by_label("Tài khoản khác")
        if another.is_visible():
            another.check()
        dialog.get_by_label("Ngân hàng").select_option(bank_code)
        dialog.get_by_label("Số tài khoản").fill(account_number)
        dialog.get_by_label("Tên chủ tài khoản").fill(account_name)

    @property
    def payout_toast(self) -> Locator:
        return self.page.get_by_text("Đã tạo lệnh rút tiền", exact=True)

    @property
    def ruled_cash_line(self) -> Locator:
        return self.page.get_by_text("chờ bạn trả tiền mặt theo phán quyết.")

    def is_displayed(self) -> bool:
        return "/seller/wallet" in self.page.url
