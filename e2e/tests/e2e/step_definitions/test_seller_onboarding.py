"""Binds identity/seller_onboarding.feature (change identity-seller-onboarding, initiative p10-backend-gaps).

Black box through the gateway; helpers in support/seller_onboarding_support.
"""

from __future__ import annotations


from pytest_bdd import scenarios

from tests.e2e.support.world import World

scenarios("identity/seller_onboarding.feature")

P95_BUDGET_S = 0.2


def _s(world: World) -> dict:
    return world.state.extra.setdefault("so", {})


















































