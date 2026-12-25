"""Edit-listing page (`/seller/{listing_id}/edit`) — reuses the ListingForm."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class SellerEditListingPage(BasePage):
    app = "seller"
    path = routes.SELLER_EDIT  # "/seller/{listing_id}/edit"
    name = "seller edit listing"

    @property
    def title_input(self) -> Locator:
        return self.page.locator("#title")

    @property
    def price_input(self) -> Locator:
        return self.page.locator("#price")

    @property
    def submit_button(self) -> Locator:
        return self.page.get_by_role("button", name="Lưu thay đổi")

    @property
    def success_message(self) -> Locator:
        return self.page.get_by_text("thành công", exact=False)

    @property
    def forbidden_result(self) -> Locator:
        """403 Result shown when the listing belongs to another seller."""
        return self.page.get_by_text("Không có quyền chỉnh sửa", exact=True)

    def is_displayed(self) -> bool:
        return self.title_input.is_visible()
