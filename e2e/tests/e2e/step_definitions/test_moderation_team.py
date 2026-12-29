"""Binds admin/moderation_team.feature (change moderation-rights)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.moderation_team_steps import *  # noqa: F401,F403

scenarios("admin/moderation_team.feature")
