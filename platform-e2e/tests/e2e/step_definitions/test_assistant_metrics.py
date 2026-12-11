"""Binds ai/assistant_metrics.feature (change eval-inline-guard)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.assistant_metrics_steps import *  # noqa: F401,F403

scenarios("../features/ai/assistant_metrics.feature")
