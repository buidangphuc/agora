"""Steps for ai/assistant_arms.feature (change eval-inline-guard)."""

from __future__ import annotations

from pytest_bdd import given, parsers, then

from tests.e2e.flows import stop_container
from tests.e2e.flows.flipt_flow import flipt_container, wait_flipt_healthy
from tests.e2e.step_definitions.assistant_guard_steps import *  # noqa: F401,F403
from tests.e2e.support import assistant_guard_support as g
from tests.e2e.support.world import World


def _seed(world: World, split: dict[str, float], attachments: dict[str, str] | None = None) -> None:
    g.registered_cleanup(world)
    g.seed_arm_flag(split, attachments)


@given("the arm flag splits control and treatment 50/50")
def flag_even(world: World) -> None:
    _seed(world, {"control": 50.0, "treatment": 50.0})


@given(
    parsers.re(
        r"the treatment variant attachment is '(?P<attachment>.+)' and every buyer gets treatment"
    )
)
def flag_attachment(world: World, attachment: str) -> None:
    g.bag(world).attachment = attachment
    _seed(world, {"control": 0.0, "treatment": 100.0}, {"treatment": attachment})


@given("Flipt is stopped")
def flipt_stopped(world: World) -> None:
    restore = stop_container(flipt_container())

    def _restore() -> None:
        restore()
        wait_flipt_healthy()
        g.delete_arm_flag()

    world.add_cleanup(_restore)


@then(parsers.parse('the replier model that received the call is "{model}"'))
def replier_model(world: World, model: str) -> None:
    c = g.bag(world).last
    models = {r["model"] for r in g.replier_requests(c)}
    assert model in models, models
