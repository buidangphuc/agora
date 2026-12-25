from pytest_bdd import scenarios

from tests.e2e.step_definitions.xu_settlement_steps import *  # noqa: F401,F403

scenarios("payment/xu_settlement.feature")
