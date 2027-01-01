"""Seller Analytics Dashboard Page (`/seller/analytics`): KPI row, funnel, revenue, range Tabs."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class SellerAnalyticsPage(BasePage):
    app = "seller"
    path = routes.SELLER_ANALYTICS
    name = "seller analytics"

    @property
    def kpi_row(self) -> Locator:
        return self.page.get_by_test_id("kpi-row")

    @property
    def impressions_card(self) -> Locator:
        return self.kpi_row.get_by_text("Lượt hiển thị", exact=True).first

    @property
    def revenue_table(self) -> Locator:
        return self.page.get_by_role("table", name="Doanh thu theo ngày")

    @property
    def stock_table(self) -> Locator:
        return self.page.get_by_role("table", name="Tồn kho")

    def is_displayed(self) -> bool:
        return "/seller/analytics" in self.page.url
