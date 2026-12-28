"""Binds admin/order_team.feature (change order-team-rights)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.order_team_steps import *  # noqa: F401,F403

scenarios("admin/order_team.feature")
