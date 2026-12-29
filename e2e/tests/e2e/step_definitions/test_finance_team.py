"""Binds admin/finance_team.feature (change finance-rights)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.finance_team_steps import *  # noqa: F401,F403

scenarios("admin/finance_team.feature")
