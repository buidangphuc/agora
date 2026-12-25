"""Account screens (ui-phase-account): the URL-driven settings shell.

API login injects the session cookie (fast); every assertion is on the real UI,
selected by role / accessible name / visible Vietnamese text.
"""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import timeouts
from src.models import User
from src.pages.account_shell_page import AccountShellPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _shell(world: World) -> AccountShellPage:
    return AccountShellPage(world.page)


def _sign_in_buyer(world: World) -> None:
    buyer = User(
        username=fake.unique_username("acct_buyer"),
        password=SETTINGS.seed_password,
        role="buyer",
    )
    login_via_api(world, buyer)


# ── Shared givens ────────────────────────────────────────────────────────
@given("a signed-in buyer on the account security page")
def buyer_on_security_page(world: World) -> None:
    _sign_in_buyer(world)
    _shell(world).open("/account/security")
    expect(_shell(world).menu).to_be_visible(timeout=timeouts.NAVIGATION)


# ── Account menu ─────────────────────────────────────────────────────────
@then(parsers.parse('the account menu marks "{label}" as the current page'))
def menu_marks_current(world: World, label: str) -> None:
    shell = _shell(world)
    expect(shell.menu_link(label)).to_have_attribute(
        "aria-current", "page", timeout=timeouts.NAVIGATION
    )
    expect(shell.current_menu_item).to_have_count(1)


@when(parsers.parse('the buyer opens "{label}" from the account menu'))
def open_from_menu(world: World, label: str) -> None:
    _shell(world).menu_link(label).click()


@then(parsers.parse('the browser is on "{path}"'))
def browser_is_on(world: World, path: str) -> None:
    world.page.wait_for_url(f"**{path}", timeout=timeouts.NAVIGATION)


@when("the buyer goes back in the browser")
def go_back(world: World) -> None:
    world.page.go_back(wait_until="domcontentloaded")
    world.page.wait_for_url("**/account/security**", timeout=timeouts.NAVIGATION)
