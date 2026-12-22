"""Binds order/fulfilment_integrity.feature (order-fulfilment-integrity, promotion-quota-integrity)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.fulfilment_integrity_steps import *  # noqa: F401,F403

scenarios("order/fulfilment_integrity.feature")
