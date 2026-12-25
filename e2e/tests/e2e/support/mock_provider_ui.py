"""Pay page and mock provider page of the buyer app (change checkout-provider-redirect)."""

from __future__ import annotations

import re

from playwright.sync_api import Locator, Page, expect

from src.constants import timeouts

MOCK_PAGE = re.compile(r".*/checkout/pay/mock/[^/?#]+")
RETURN_PAGE = re.compile(r".*/checkout/pay/return\?attempt=[^&#]+")


def open_mock_provider(page: Page) -> None:
    """From the pay page of an order to the page of the mock provider."""
    pay = page.get_by_role("button", name="Thanh toán", exact=True)
    expect(pay).to_be_enabled(timeout=timeouts.NAVIGATION)
    page.wait_for_timeout(500)
    pay.click()
    page.wait_for_url(MOCK_PAGE, timeout=timeouts.NAVIGATION, wait_until="commit")


def outcome_button(page: Page, label: str) -> Locator:
    button = page.get_by_role("button", name=label)
    expect(button).to_be_enabled(timeout=timeouts.NAVIGATION)
    page.wait_for_timeout(500)
    return button


def pay_at_mock_provider(page: Page, label: str) -> None:
    open_mock_provider(page)
    outcome_button(page, label).click()
    page.wait_for_url(RETURN_PAGE, timeout=timeouts.NAVIGATION, wait_until="commit")
