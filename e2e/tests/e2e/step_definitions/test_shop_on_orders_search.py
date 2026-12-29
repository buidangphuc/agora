"""Binds shop/shop_on_orders_search.feature (change shop-on-orders-search)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.order_multishop_checkout_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.shop_on_orders_search_steps import *  # noqa: F401,F403

scenarios("shop/shop_on_orders_search.feature")
