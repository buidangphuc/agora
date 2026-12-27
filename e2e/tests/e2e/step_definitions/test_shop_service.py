"""Binds shop/shop_service.feature (change shop-service)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.shop_service_steps import *  # noqa: F401,F403

scenarios("shop/shop_service.feature")
