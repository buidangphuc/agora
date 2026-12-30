"""Binds admin/insight_and_referral_teams.feature (change admin-scope-removal)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.insight_and_referral_teams_steps import *  # noqa: F401,F403

scenarios("admin/insight_and_referral_teams.feature")
