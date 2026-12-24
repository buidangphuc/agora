"""SSE route token lifetime (sse-stream-lifetime, capability edge-stream-and-http-policy).

Black box through the gateway: a real HTTP client reads /api/events/live as a stream. An
authenticated room (`user:{sub}`) must end with a final `event: unauthenticated` and a clean close
when the token expires or its session is revoked; a public room is never cut.

Expiry uses a token signed with the LOCAL dev identity key (exp set short). Revocation uses real
logins, two sessions of one buyer, and a private gateway (stack image + env) whose
STREAM_REVOCATION_CHECK_SECONDS is 1.
"""

from __future__ import annotations



from tests.e2e.support.world import World

REVOKE_CUT_S = 4.0


def _x(world: World) -> dict:
    return world.state.extra






# ── Givens ───────────────────────────────────────────────────────────────


# ── Whens ────────────────────────────────────────────────────────────────


# ── Thens ────────────────────────────────────────────────────────────────


