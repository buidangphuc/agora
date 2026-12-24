"""Binds featurestore/order_features.feature to its step definitions."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.ofb_steps import *  # noqa: F401,F403

scenarios("featurestore/order_features.feature")
