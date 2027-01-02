"""Binds engagement/favourite_hearts.feature."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F403
from tests.e2e.step_definitions.favourite_hearts_steps import *  # noqa: F403
from tests.e2e.step_definitions.login_return_steps import *  # noqa: F403

scenarios("../features/engagement/favourite_hearts.feature")
