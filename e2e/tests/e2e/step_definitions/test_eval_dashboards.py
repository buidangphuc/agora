"""Binds ops/eval_dashboards.feature to its step definitions."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_dashboards_steps import *  # noqa: F401,F403

scenarios("ops/eval_dashboards.feature")
