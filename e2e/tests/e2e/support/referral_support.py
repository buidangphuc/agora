"""Referral calls through the gateway: codes, invited sign-ups and what the inviter sees."""

from __future__ import annotations

from tests.e2e.support import oic_order_support as s
from tests.e2e.support.srm_support import eventually

REFERRAL = "/platform.referral.v1.ReferralService"
ATTRIBUTION_WAIT_S = 30.0


def create_code(w: s.OicWorld, inviter: s.Actor) -> str:
    code = s.ok(s.post(w, inviter, REFERRAL, "CreateReferralCode", {})).get("code")
    assert code, "CreateReferralCode returned no code"
    return code


def summary(w: s.OicWorld, inviter: s.Actor) -> dict:
    return s.ok(s.post(w, inviter, REFERRAL, "GetMyReferral", {}))


def wait_invited(w: s.OicWorld, inviter: s.Actor, count: int) -> None:
    """Only the first order after the attribution earns a reward, so wait for it before ordering."""
    eventually(
        lambda: int(summary(w, inviter).get("invitedCount") or 0) == count,
        f"{count} attributed sign-up(s) of the inviter",
        ATTRIBUTION_WAIT_S,
        0.5,
    )
