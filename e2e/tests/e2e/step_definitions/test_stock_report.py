"""Binds seller/stock_report.feature (seller-stock-report)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.stock_report_steps import *  # noqa: F401,F403

scenarios("seller/stock_report.feature")
