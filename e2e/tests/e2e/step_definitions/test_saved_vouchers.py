"""Binds frontend/saved_vouchers.feature (changes saved-vouchers and platform-voucher-delete)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.saved_vouchers_steps import *  # noqa: F401,F403

scenarios("frontend/saved_vouchers.feature")
