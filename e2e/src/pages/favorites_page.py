"""Favorites page (`/favorites`)."""

from __future__ import annotations

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class FavoritesPage(BasePage):
    path = routes.FAVORITES
    name = "favorites"

    @property
    def items(self) -> Locator:
        return self.page.locator('a[href^="/listing/"]')

    @property
    def heading(self) -> Locator:
        return self.page.get_by_text("Sản phẩm yêu thích", exact=False)

    def count(self) -> int:
        return self.items.count()

    def is_displayed(self) -> bool:
        return "/favorites" in self.page.url

    # ── Wishlist collections (the engagement service) ──────────────────────────

    @property
    def collection_rows(self) -> Locator:
        return self.page.get_by_test_id("collection-row")
