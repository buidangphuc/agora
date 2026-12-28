from pytest_bdd import scenarios

from tests.e2e.step_definitions.shop_everywhere_steps import *  # noqa: F401,F403

scenarios("shop/shop_everywhere.feature")
