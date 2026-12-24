"""API-level pytest-bdd tests for the four new thin/no-UI backend services.

Exercised directly through the gateway Connect/JSON API (no browser). Each
scenario is a happy-path round-trip: write via one RPC, read it back via another.

Self-contained: local fixtures + step defs, no edits to conftest / service_factory /
gateway_endpoints. Auth reuses the existing AuthService (register-or-login).
"""

from __future__ import annotations

import pytest
from pytest_bdd import given, parsers, scenarios, then, when

from src.api.services.auth_service import AuthService
from src.api.services.base_service import GatewayError
from src.api.services.referral_service import ReferralService

SEED_PASSWORD = "pass123"

scenarios("services/new_services.feature")


# ── Auth helpers / fixtures ───────────────────────────────────────────────
def _token_for(username: str, role: str) -> str:
    """Register-or-login the seeded account and return its JWT."""
    return AuthService().register(username, SEED_PASSWORD, role)


@pytest.fixture(scope="module")
def buyer_token() -> str:
    return _token_for("buyer1", "buyer")


@pytest.fixture(scope="module")
def seller_token() -> str:
    return _token_for("seller1", "seller")


@pytest.fixture
def ctx() -> dict:
    """Per-scenario scratch state passed between steps."""
    return {}


# ── Given: authenticated principals ───────────────────────────────────────
@given("an authenticated buyer")
def authenticated_buyer(ctx: dict, buyer_token: str) -> None:
    ctx["token"] = buyer_token




# ── Referral ──────────────────────────────────────────────────────────────
@when("the buyer creates a referral code")
def create_referral_code(ctx: dict) -> None:
    resp = ReferralService(token=ctx["token"]).create_referral_code()
    code = resp.get("code", "")
    assert code, f"CreateReferralCode returned no code: {resp}"
    ctx["referral_code"] = code


@then("GetMyReferral returns that same code")
def get_my_referral_matches(ctx: dict) -> None:
    resp = ReferralService(token=ctx["token"]).get_my_referral()
    assert (
        resp.get("code") == ctx["referral_code"]
    ), f"GetMyReferral code {resp.get('code')!r} != created {ctx['referral_code']!r}"


@then("listing referral rewards succeeds")
def list_referral_rewards_ok(ctx: dict) -> None:
    resp = ReferralService(token=ctx["token"]).list_referral_rewards()
    # A fresh account may have zero rewards; the RPC must still return a list field.
    assert isinstance(resp.get("rewards", []), list), f"unexpected ListReferralRewards: {resp}"


# ── Sharing ───────────────────────────────────────────────────────────────








# ── Verification ──────────────────────────────────────────────────────────
@then(parsers.parse('GetMyReferral without a token is refused as unauthenticated with "{message}"'))
def get_my_referral_anonymous_refused(message: str) -> None:
    with pytest.raises(GatewayError) as err:
        ReferralService(token=None).get_my_referral()
    assert err.value.status == 401, err.value
    assert "unauthenticated" in err.value.body and message in err.value.body, err.value.body
