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
