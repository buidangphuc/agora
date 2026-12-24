"""Steps for change analytics-experiment-reports (retention, experiment readout, AI surface, exposure)."""

from __future__ import annotations

from typing import Any

from pytest_bdd import given, then, when

from tests.e2e.support import adq_support as adq
from tests.e2e.support import experiment_reports_support as x
from tests.e2e.support.vietnam_time import vietnam_monday
from tests.e2e.support.world import World

P95_BUDGET_S = 2.0


def _bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("exr", {})


@given("the seeded admin for experiment reports")
def seeded_admin(world: World) -> None:
    _bag(world)["admin"] = adq.admin_token(world)


def _procedures() -> list[tuple[str, str, Any]]:
    return [
        (x.RETENTION, "cohorts", lambda: x.retention_body(vietnam_monday(x.now()), 4)),
        (x.READOUT, "windowDays", lambda: x.readout_body(x.unique("access"))),
        (x.AI_SURFACE, "rows", x.ai_body),
    ]


@when("the admin calls the three report procedures through the gateway")
def admin_calls_all(world: World) -> None:
    bag = _bag(world)
    bag["resps"] = {p: x.call(p, make(), bag["admin"]) for p, _, make in _procedures()}


@then("each procedure answers HTTP 200 with its response field")
def each_200(world: World) -> None:
    for path, field, _ in _procedures():
        resp = _bag(world)["resps"][path]
        assert resp.status_code == 200, f"{path}: {resp.status_code} {resp.text[:300]}"
        body = resp.json()
        if field == "windowDays":
            assert int(body.get(field, 0)) == 7, (path, body)
        else:
            assert isinstance(body.get(field, []), list), (path, body)
