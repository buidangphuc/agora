"""Binds frontend/buyer_stop_harm.feature (change buyer-stop-harm)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.buyer_stop_harm_steps import *  # noqa: F401,F403

scenarios("frontend/buyer_stop_harm.feature")
