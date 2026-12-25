from pytest_bdd import scenarios

from tests.e2e.step_definitions.checkout_xu_steps import *  # noqa: F401,F403

scenarios("order/checkout_xu.feature")
