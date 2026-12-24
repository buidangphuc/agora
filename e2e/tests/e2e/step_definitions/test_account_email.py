"""Binds the features of change account-email (capabilities auth, identity-account-deletion, ui-account)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.account_email_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403

scenarios(
    "identity/account_email.feature",
    "identity/account_email_erasure.feature",
    "frontend/account_email_ui.feature",
)
