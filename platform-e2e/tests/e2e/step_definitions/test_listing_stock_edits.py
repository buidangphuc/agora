"""Binds listing/listing_stock_edits.feature (change listing-stock-and-tracking-integrity)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.listing_stock_edits_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403

scenarios("listing/listing_stock_edits.feature")
