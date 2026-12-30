"""Binds admin/customer_care_team.feature (change customer-care-rights)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.customer_care_team_steps import *  # noqa: F401,F403

scenarios("admin/customer_care_team.feature")
