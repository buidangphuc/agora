"""Cockpit insight panels (change admin-insights-panels): placements, retention, experiments, AI."""

from __future__ import annotations

import re

from playwright.sync_api import Locator

from tests.e2e.step_definitions.experiment_reports_steps import *  # noqa: F401,F403
from tests.e2e.support.world import World

PAGE_LOAD_MS = 90_000
POLL_S = 90.0
PERCENT = re.compile(r"^\d+\.\d%$")


def _bag(world: World) -> dict:
    return world.state.extra.setdefault("aip", {})


def _open(world: World, query: str = "") -> None:
    world.page.goto(f"{world.settings.admin_base_url}/admin/cockpit{query}", timeout=PAGE_LOAD_MS)
    world.page.wait_for_load_state("networkidle")


def _panel(world: World, test_id: str) -> Locator:
    return world.page.get_by_test_id(test_id)


def _row(world: World, test_id: str, text: str) -> Locator:
    return _panel(world, test_id).locator("tr", has_text=text)


def _cells(row: Locator) -> list[str]:
    return [c.strip() for c in row.first.locator("td").all_inner_texts()]
