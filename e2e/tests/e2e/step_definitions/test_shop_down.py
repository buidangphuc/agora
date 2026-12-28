"""Binds ops/shop_down.feature (change shop-rules)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.shop_down_steps import *  # noqa: F401,F403

scenarios("../features/ops/shop_down.feature")
