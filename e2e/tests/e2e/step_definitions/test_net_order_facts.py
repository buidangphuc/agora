"""Binds analytics/net_order_facts.feature (order-facts-corrections)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.net_order_facts_steps import *  # noqa: F401,F403

scenarios("analytics/net_order_facts.feature")
