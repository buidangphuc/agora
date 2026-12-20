from pytest_bdd import scenarios

from tests.e2e.step_definitions.password_reset_privacy_steps import *  # noqa: F403

scenarios("../features/auth/password_reset_privacy.feature")
