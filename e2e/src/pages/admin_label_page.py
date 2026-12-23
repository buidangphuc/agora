from __future__ import annotations

import re

from playwright.sync_api import Locator

from src.core.base_page import BasePage

EMPTY_QUEUE = "Hết việc cần gán nhãn"
FORBIDDEN_TITLE = "Không có quyền"
FORBIDDEN_WORDS = ("eval", "judge", "guard", "synthetic", "arm", "model", "gold", "control")


def forbidden_word_hits(text: str, words: tuple[str, ...] = FORBIDDEN_WORDS) -> list[str]:
    return [w for w in words if re.search(rf"\b{re.escape(w)}\b", text, re.IGNORECASE)]


class AdminLabelPage(BasePage):
    path = "/label"
    name = "admin label"
    base_url_setting = "admin_base_url"

    def is_displayed(self) -> bool:
        return self.pass_choice.is_visible()

    @property
    def pass_choice(self) -> Locator:
        return self.page.get_by_role("radio", name="Đạt", exact=True).or_(
            self.page.get_by_role("button", name="Đạt", exact=True)
        ).first

    @property
    def fail_choice(self) -> Locator:
        return self.page.get_by_role("radio", name="Không đạt", exact=True).or_(
            self.page.get_by_role("button", name="Không đạt", exact=True)
        ).first

    @property
    def submit(self) -> Locator:
        return self.page.get_by_role("button", name=re.compile(r"^(Gửi|Gửi nhãn|Nộp)$"))

    @property
    def forbidden(self) -> Locator:
        return self.page.get_by_text(FORBIDDEN_TITLE)

    @property
    def empty_queue(self) -> Locator:
        return self.page.get_by_text(EMPTY_QUEUE)

    @property
    def nav_links(self) -> Locator:
        return self.page.locator("nav a[href], header a[href]")

    def visible_text(self) -> str:
        return self.page.locator("body").inner_text()

    def mark_pass_and_submit(self) -> None:
        self.wait_until_interactive(self.pass_choice)
        self.pass_choice.click()
        self.wait_until_interactive(self.submit)
        self.submit.click()
