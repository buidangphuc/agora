"""Binds order/shipment_tracking_access.feature (change listing-stock-and-tracking-integrity)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.shipment_tracking_access_steps import *  # noqa: F401,F403

scenarios("order/shipment_tracking_access.feature")
