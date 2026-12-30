"""Binds order/shipping_from_shop.feature (change shipping-from-shop)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.order_multishop_checkout_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.shipping_from_shop_steps import *  # noqa: F401,F403

scenarios("order/shipping_from_shop.feature")
