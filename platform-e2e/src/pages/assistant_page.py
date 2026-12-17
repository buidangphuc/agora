"""AI Assistant Page (`/assistant`)."""

from __future__ import annotations

import re

from playwright.sync_api import Locator

from src.constants import routes
from src.core.base_page import BasePage


class AssistantPage(BasePage):
    path = routes.ASSISTANT
    name = "assistant"

    @property
    def chat_input(self) -> Locator:
        return self.page.get_by_placeholder("Nhập câu hỏi", exact=False)

    @property
    def send_button(self) -> Locator:
        return self.page.get_by_role("button", name="Gửi").first

    @property
    def ai_replies(self) -> Locator:
        return self.page.locator("div.rounded-2xl")

    @property
    def thumbs_up(self) -> Locator:
        return self.page.get_by_role("button", name=re.compile(r"^(thumbs?[- ]?up|hữu ích|👍)$", re.I))

    @property
    def thumbs_down(self) -> Locator:
        return self.page.get_by_role(
            "button", name=re.compile(r"^(thumbs?[- ]?down|không hữu ích|👎)$", re.I)
        )

    @property
    def alerts(self) -> Locator:
        return self.page.locator('[role="alert"]:not(#__next-route-announcer__)')

    def body_text(self) -> str:
        return self.page.locator("body").inner_text()

    def is_displayed(self) -> bool:
        return "/assistant" in self.page.url
