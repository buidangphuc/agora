"""StreamChat token lifetime (authz-residuals-2, capability edge-stream-and-http-policy).

Black box through the gateway with the Connect streaming envelope (see
tests/e2e/support/pear_edge_support.py). The model provider is the LLM fake: the directive
`[[fake primary=hang fb1=hang fb2=hang]]` makes every provider call hang, so the stream is still
open when the token expires or its session is revoked. ai's own first-token timeout is 2 s
per target and the chain has 3 targets (llm-fake overlay), so without the gateway's cut the stream would
end after about 6 s with `unavailable`, never `unauthenticated`.

Expiry uses a token signed with the LOCAL dev identity key (exp set short). Revocation uses real
logins, two sessions of one buyer, and a private gateway (stack image + env) whose
STREAM_REVOCATION_CHECK_SECONDS is 1; the stack's own gateway keeps the default of 5.
"""

from __future__ import annotations



from tests.e2e.support.world import World

# ai's chain (2 s first-token timeout x 3 targets) ends a held stream after about 6 s.
REVOKE_CUT_S = 4.0


def _x(world: World) -> dict:
    return world.state.extra


# ── Givens ───────────────────────────────────────────────────────────────


# ── Whens ────────────────────────────────────────────────────────────────


# ── Thens ────────────────────────────────────────────────────────────────
