"""Grafana dashboards of the "LLM eval" folder, driven in the browser."""

from __future__ import annotations

import os

from playwright.sync_api import Locator, Page
from playwright.sync_api import TimeoutError as PlaywrightTimeoutError


class GrafanaPage:
    def __init__(self, page: Page) -> None:
        self.page = page
        self.base = os.getenv("GRAFANA_URL", "http://localhost:3003").rstrip("/")

    def login(self, user: str = "admin", password: str = "admin") -> None:
        self.page.goto(f"{self.base}/login")
        self.page.get_by_test_id("data-testid Username input field").fill(user)
        self.page.get_by_test_id("data-testid Password input field").fill(password)
        self.page.get_by_test_id("data-testid Login button").click()
        skip = self.page.get_by_test_id("data-testid Skip change password button").or_(
            self.page.get_by_role("button", name="Skip")
        )
        try:
            skip.first.wait_for(state="visible", timeout=5_000)
            skip.first.click()
        except PlaywrightTimeoutError:
            pass
        self.page.wait_for_url(lambda url: "/login" not in url, timeout=30_000)

    def open_dashboard(self, uid: str) -> None:
        self.page.goto(f"{self.base}/d/{uid}?kiosk")
        self.page.wait_for_load_state("networkidle")

    def panel(self, title: str) -> Locator:
        return self.page.locator(f'[data-testid="data-testid Panel header {title}"]').first

    def panel_with_title_like(self, fragment: str) -> Locator:
        return self.page.locator('[data-testid^="data-testid Panel header"]').filter(has_text=fragment).first

    def legend_items(self, panel: Locator) -> list[str]:
        return [t.strip() for t in panel.locator('[data-testid="data-testid VizLegend series ' + '"]').all_inner_texts()] or [
            t.strip() for t in panel.locator('[class*="legend"] button, [class*="legend"] label').all_inner_texts()
        ]

    def has_legend(self, panel: Locator, series: str) -> bool:
        return panel.locator('[data-testid^="data-testid VizLegend series"]').filter(has_text=series).count() > 0

    def legend_color(self, panel: Locator, series: str) -> str:
        item = panel.locator('[data-testid^="data-testid VizLegend series"]').filter(has_text=series).first
        return item.locator('[data-testid="series-icon"]').first.evaluate(
            "e => { const s = getComputedStyle(e); return s.backgroundImage !== 'none' ? s.backgroundImage : s.backgroundColor; }"
        )

    def row_backgrounds(self, panel: Locator, cell_text: str) -> list[str]:
        cell = panel.get_by_role("cell", name=cell_text, exact=True).or_(
            panel.get_by_role("gridcell", name=cell_text, exact=True)
        ).first
        return cell.evaluate(
            "e => { const row = e.closest('[role=row]') || e.parentElement;"
            " return [row, ...row.querySelectorAll('*')].map(n => getComputedStyle(n).backgroundColor); }"
        )

    def red_pixels(self, panel: Locator) -> int:
        return panel.evaluate(
            "e => [...e.querySelectorAll('canvas')].reduce((n, c) => {"
            " const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data; let k = 0;"
            " for (let i = 0; i < d.length; i += 4) { if (d[i + 3] > 200 && d[i] > 200 && d[i + 1] < 110 && d[i + 2] < 110) k++; }"
            " return n + k; }, 0)"
        )

    def threshold_lines(self, panel: Locator) -> int:
        return panel.locator("canvas").count()
