"""Reviews of one listing in the seller app (`/seller/<id>/reviews`, change review-seller-reply)."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.core.base_page import BasePage

FIELD = "Phản hồi của shop"
SEND = "Gửi phản hồi"
REFUSED = "Nội dung có số điện thoại, email, đường dẫn hoặc từ ngữ không được phép."


class SellerReviewsPage(BasePage):
    path = "/seller"
    name = "seller reviews"
    base_url_setting = "seller_base_url"

    def is_displayed(self) -> bool:
        return self.items.first.is_visible()

    @property
    def items(self) -> Locator:
        return self.page.get_by_test_id("seller-review")

    @property
    def field(self) -> Locator:
        return self.page.get_by_label(FIELD)

    def reply(self, body: str) -> None:
        button = self.page.get_by_role("button", name=SEND, exact=True)
        self.field.fill(body)
        self.wait_until_interactive(button)
        button.click()
