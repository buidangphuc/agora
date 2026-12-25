"""Binds order/cod_refund_claims.feature (cod-refund-abuse)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.cod_refund_claims_steps import *  # noqa: F401,F403

scenarios("order/cod_refund_claims.feature")
