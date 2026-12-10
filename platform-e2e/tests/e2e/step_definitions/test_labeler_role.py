"""Binds identity/labeler_role.feature (change eval-labeler-role, capability identity-labeler-role)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.labeler_role_steps import *  # noqa: F401,F403

scenarios("identity/labeler_role.feature")
