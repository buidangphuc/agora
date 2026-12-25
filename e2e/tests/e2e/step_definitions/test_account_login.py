"""Binds the features of change phone-email-login (auth, login-enforcement, user-display-name)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.account_login_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403

scenarios(
    "identity/phone_login.feature",
    "identity/suspension_sweep.feature",
    "identity/display_name.feature",
)
