"""Steps for ai/assistant_metrics.feature (change eval-inline-guard)."""

from __future__ import annotations

import re

from pytest_bdd import given, parsers, then

from tests.e2e.step_definitions.assistant_arms_steps import *  # noqa: F401,F403
from tests.e2e.support import assistant_guard_support as g
from tests.e2e.support.world import World


@given(parsers.re(r"the metric (?P<name>\w+) with (?P<labels>.+) is recorded"))
def metric_recorded(world: World, name: str, labels: str) -> None:
    parsed = dict(re.findall(r'(\w+) "([^"]*)"', labels))
    assert parsed, f"no labels in {labels!r}"
    b = g.bag(world)
    b.extra["metric"] = (name, parsed, g.sample(g.scrape_text(), name, **parsed))


@then(parsers.parse("that metric increased by {n:d}"))
def metric_increased(world: World, n: int) -> None:
    name, labels, before = g.bag(world).extra["metric"]
    now = g.wait_sample_delta(name, before, n, **labels)
    assert now - before == n, f"{name}{labels} rose by {now - before}, wanted exactly {n}"


@then("the metrics scrape does not contain the buyer's principal id")
def metrics_no_user(world: World) -> None:
    c = g.bag(world).last
    assert c.status == 200, c.code
    text = g.scrape_text()
    assert c.principal and c.principal not in text, "the metrics scrape contains the principal id"


@then(parsers.parse('the metrics scrape contains "{name}"'))
def metrics_contains(world: World, name: str) -> None:
    assert name in g.scrape_text(), f"{name} is not exposed on /metrics"
