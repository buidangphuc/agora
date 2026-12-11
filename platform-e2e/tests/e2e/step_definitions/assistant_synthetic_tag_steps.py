"""Steps for ai/assistant_synthetic_tag.feature (change eval-inline-guard)."""

from __future__ import annotations

from pytest_bdd import parsers, when

from tests.e2e.step_definitions.assistant_guard_steps import *  # noqa: F401,F403
from tests.e2e.support import assistant_guard_support as g
from tests.e2e.support.world import World


@when(
    parsers.parse(
        'the eval runner calls ShoppingAssistant by direct gRPC as service "{principal}" with scope "{scope}"'
    )
)
def direct_service(world: World, principal: str, scope: str) -> None:
    c = g.ask_direct(
        world,
        "LISTING giá bao nhiêu",
        principal_id=principal,
        principal_type="service",
        scopes=scope,
    )
    assert c.status == 200, f"direct call as service {principal!r} failed: {c.code}"


@when(
    parsers.parse(
        'the eval runner calls ShoppingAssistant by direct gRPC as user "{principal}" with scope "{scope}"'
    )
)
def direct_user(world: World, principal: str, scope: str) -> None:
    c = g.ask_direct(
        world, "LISTING giá bao nhiêu", principal_id=principal, principal_type="user", scopes=scope
    )
    assert c.status == 200, f"direct call as user {principal!r} failed: {c.code}"
