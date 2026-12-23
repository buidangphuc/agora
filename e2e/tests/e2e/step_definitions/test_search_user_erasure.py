"""Binds search/search_user_erasure.feature (change listing-stock-and-tracking-integrity)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.search_user_erasure_steps import *  # noqa: F401,F403

scenarios("search/search_user_erasure.feature")
