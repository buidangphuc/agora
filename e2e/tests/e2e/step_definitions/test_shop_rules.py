"""Binds shop/shop_rules.feature (change shop-rules)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.shop_rules_steps import *  # noqa: F401,F403

scenarios("shop/shop_rules.feature")
