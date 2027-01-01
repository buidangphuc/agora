"""Binds seller/order_statement.feature (change seller-money-e2e-and-removals)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.order_statement_steps import *  # noqa: F401,F403

scenarios("seller/order_statement.feature")
