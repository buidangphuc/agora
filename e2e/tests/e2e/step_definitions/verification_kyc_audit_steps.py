"""KYC review audit trail (change verification-kyc-audit, initiative q3-audit-log).

Drives ReviewKyc through the gateway and reads the trail back with QueryAuditLog as the
seeded admin via support/audit_support (import only). Reuses the Given/When/Then steps of
verification_access_steps for the submission, the admin login and the status assertions.
"""

from __future__ import annotations

import base64
import json

from pytest_bdd import then

from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World

KYC_TARGET = "kyc_submission"


def _x(world: World) -> dict:
    return world.state.extra


def _sub(token: str) -> str:
    """The user id (JWT `sub`) of a gateway token."""
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload))["sub"]












@then("no audit event exists for the submission")
def no_event(world: World) -> None:
    aud.assert_no_event(world, target_type=KYC_TARGET, target_id=_x(world)["kyc_id"])
