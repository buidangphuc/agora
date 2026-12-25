from pytest_bdd import scenarios

from tests.e2e.step_definitions.xu_account_steps import *  # noqa: F401,F403

scenarios("promotion/xu_account.feature")
