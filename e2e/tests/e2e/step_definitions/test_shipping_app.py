"""Binds admin/shipping_app.feature (change shipping-app)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.shipping_app_steps import *  # noqa: F401,F403

scenarios("admin/shipping_app.feature")
