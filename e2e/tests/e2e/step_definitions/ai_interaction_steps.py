"""Shared helpers of the AI surface scenarios: the assistant, Magic Listing and their pages."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import AssistantPage, SellerNewListingPage
from tests.e2e.support import srm_support as srm
from tests.e2e.support.apps import app_url
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra


# ── Assistant ────────────────────────────────────────────────────────────
def _assistant(world: World) -> AssistantPage:
    return AssistantPage(world.page)


def _ask(world: World, question: str) -> None:
    page = _assistant(world)
    page.wait_until_interactive(page.chat_input)
    page.chat_input.fill(question)
    expect(page.send_button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.send_button.click()


def _cards(world: World):  # noqa: ANN202
    return world.page.get_by_role("link", name="Xem Ngay")


def ensure_answerable(world: World, question: str) -> None:
    """Publish an in-stock listing titled with the question, cheap enough for any price cap, and
    wait until search returns it, so the assistant has a product to ground its answer on."""
    label = f"ai-{len(srm.ctx(world).listings)}"
    srm.create_listing(world, label, stock=5, title_suffix=question, price=100_000)
    srm.wait_indexed(world, label)


# ── Magic Listing ────────────────────────────────────────────────────────
def _form(world: World) -> SellerNewListingPage:
    return SellerNewListingPage(world.page)


@when("the seller opens the new listing form for Magic Listing")
def open_form(world: World) -> None:
    goto_streamed(world.page, app_url(world.settings, "/seller/new"))
    form = _form(world)
    expect(form.title_input).to_be_visible(timeout=timeouts.NAVIGATION)
    form.wait_until_interactive(form.title_input)
    form.title_input.fill("Laptop Dell XPS 13 9340 Chính Hãng")


@when("the seller generates a Magic Listing draft")
def generate(world: World) -> None:
    form = _form(world)
    expect(form.magic_generate).to_be_enabled(timeout=timeouts.DEFAULT)
    n = _x(world).get("ai_drafts", 0)
    form.magic_generate.click()
    expect(form.magic_suggestion).to_be_visible(timeout=timeouts.LONG)
    _x(world)["ai_drafts"] = n + 1
    world.page.wait_for_timeout(500)
