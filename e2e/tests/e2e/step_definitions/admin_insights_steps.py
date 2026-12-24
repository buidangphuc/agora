"""Cockpit insight panels (change admin-insights-panels): placements, retention, experiments, AI."""

from __future__ import annotations

import re
import time
from collections.abc import Callable

from playwright.sync_api import Locator, expect
from pytest_bdd import given, then, when

from src.constants import timeouts
from tests.e2e.step_definitions.experiment_reports_steps import *  # noqa: F401,F403
from tests.e2e.support import experiment_reports_support as x
from tests.e2e.support import roe_support as roe
from tests.e2e.support import tii_support as tii
from tests.e2e.support.vietnam_time import vietnam_monday
from tests.e2e.support.world import World

PANELS = (
    "insights_placements",
    "insights_retention",
    "insights_experiments",
    "insights_ai_surfaces",
)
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


def _reload_until(world: World, ready: Callable[[], bool], what: str) -> None:
    deadline = time.monotonic() + POLL_S
    while time.monotonic() < deadline:
        if ready():
            return
        world.page.reload()
        world.page.wait_for_load_state("networkidle")
    raise AssertionError(
        f"{what}: never shown within {POLL_S:.0f}s; page text={world.page.inner_text('body')[:600]!r}"
    )


def _row(world: World, test_id: str, text: str) -> Locator:
    return _panel(world, test_id).locator("tr", has_text=text)


def _cells(row: Locator) -> list[str]:
    return [c.strip() for c in row.first.locator("td").all_inner_texts()]


@given("home_feed impressions served by two different model versions were tracked")
def seed_placements(world: World) -> None:
    bag = _bag(world)
    models = [roe.unique("model-a"), roe.unique("model-b")]
    bag["models"] = models
    beacons = []
    for model in models:
        beacons.append(
            roe.beacon(
                "impression",
                listing_id=roe.unique("listing"),
                anonymous_id=roe.unique("anon"),
                impression_id=roe.unique("imp"),
                placement_id="home_feed",
                model_version=model,
            )
        )
    roe.post(beacons)


@given("3 buyers signed up this week")
def seed_signups(world: World) -> None:
    for _ in range(3):
        token, _ = tii.register_buyer()
        x.post_beacons([x.beacon("sign_up")], token)
    _bag(world)["week"] = vietnam_monday(x.now()).date().isoformat()


@when("the admin opens the insights cockpit")
def open_cockpit(world: World) -> None:
    _open(world)


@then("the four insight panels are present on the page")
def four_panels(world: World) -> None:
    for test_id in PANELS:
        expect(_panel(world, test_id)).to_be_visible(timeout=timeouts.DEFAULT)


@then("the placements panel lists one row per model version with its stored value verbatim")
def placements_rows(world: World) -> None:
    models = _bag(world)["models"]
    panel = _panel(world, "insights_placements")
    _reload_until(
        world,
        lambda: all(_row(world, "insights_placements", m).count() >= 1 for m in models),
        "placement rows",
    )
    for model in models:
        rows = _row(world, "insights_placements", model)
        assert rows.count() == 1, (model, rows.count())
        assert "home_feed" in rows.first.inner_text(), rows.first.inner_text()
    expect(panel).not_to_contain_text("Tạm thời không có số liệu")


@then(
    "the retention panel shows a row for this week's cohort with a size of at least 3 and percentage cells"
)
def retention_row(world: World) -> None:
    week = _bag(world)["week"]
    _reload_until(world, lambda: _row(world, "insights_retention", week).count() >= 1, "cohort row")
    cells = _cells(_row(world, "insights_retention", week))
    assert week in cells, cells
    sizes = [int(c) for c in cells if c.isdigit()]
    assert sizes and max(sizes) >= 3, cells
    assert any(PERCENT.match(c) for c in cells), cells
