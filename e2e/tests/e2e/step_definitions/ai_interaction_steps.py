"""Shared helpers of the AI surface scenarios: the assistant, Magic Listing and their pages."""

from __future__ import annotations

from playwright.sync_api import expect

from src.constants import timeouts
from src.pages import AssistantPage
from tests.e2e.support import srm_support as srm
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
