"""Binds the features of change password-reset-by-email (capabilities auth, ui-account)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.password_reset_steps import *  # noqa: F401,F403

scenarios(
    "identity/password_reset.feature",
    "frontend/password_reset_ui.feature",
)
