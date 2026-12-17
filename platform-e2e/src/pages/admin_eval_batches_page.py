from __future__ import annotations

from src.core.base_page import BasePage


class AdminEvalBatchesPage(BasePage):
    path = "/admin/eval/batches"
    name = "admin eval batches"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.page.get_by_role("button", name="Tạo lô").is_visible()
