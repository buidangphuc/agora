"""UI steps for seller-fee-breakdown-ui (initiative monetization).

Setup goes through the gateway (the `plp` world of psc_steps: real shop, voucher, buyer, online
payment and refund flows); the browser is signed in by injecting the actor's session cookie.
The card is located by its title; its rows by the amounts they carry, since the spec fixes the
title, the amounts, the rate and the two messages but no row label.
"""

from __future__ import annotations


from playwright.sync_api import Locator

from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.psc_steps import *  # noqa: F401,F403
from tests.e2e.support.world import World

CARD_TITLE = "Đối soát thanh toán"


def _sign_in(world: World, actor) -> None:
    world.context.clear_cookies()
    world.context.add_cookies(session_cookies(world.settings, actor.token))
    world.service_factory.set_token(actor.token)


def _card(world: World, marker: str = "₫") -> Locator:
    title = f"//*[normalize-space(text())='{CARD_TITLE}']"
    return world.page.locator(f"xpath={title}/ancestor::*[contains(., '{marker}')][1]").first
