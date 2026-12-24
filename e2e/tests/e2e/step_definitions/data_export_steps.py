"""identity-data-export: ExportMyData through the gateway (change identity-data-export)."""

from __future__ import annotations


from tests.e2e.support import data_export_support as de
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra


def _users(world: World) -> dict[str, dict]:
    return _x(world).setdefault("exp_users", {})


def _doc(world: World) -> dict:
    return _x(world)["exp_doc"]


def _seed(
    world: World, name: str, addresses: int, sessions: int, events: int, consents: int
) -> dict:
    user = ue.register_user("buyer", "exp_b")
    _users(world)[name] = user
    _x(world)[f"exp_addr_{name}"] = de.add_addresses(user, addresses)
    ok = max(sessions - 2, 0)
    de.extra_logins(user, ok=ok, failed=max(events - 1 - ok, 0))
    have = de.consent_total(user)
    if consents > have:
        purposes = ["CONSENT_PURPOSE_ANALYTICS", "CONSENT_PURPOSE_MARKETING",
                    "CONSENT_PURPOSE_PERSONALIZATION"][: consents - have]  # fmt: skip
        de.record_consents(user, purposes)
    return user












