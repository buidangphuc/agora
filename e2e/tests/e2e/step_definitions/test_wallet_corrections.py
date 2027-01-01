"""Binds admin/wallet_corrections.feature (change seller-money-e2e-and-removals)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.wallet_corrections_steps import *  # noqa: F401,F403

scenarios("admin/wallet_corrections.feature")
