"""Binds admin/user_team.feature (change kyc-user-rights)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.user_team_steps import *  # noqa: F401,F403

scenarios("admin/user_team.feature")
