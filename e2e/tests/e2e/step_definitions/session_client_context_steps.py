"""Session client context (change: frontend-session-client-context).

Black-box: two real browser contexts with different user agents. The first signs in through
the login form (UA 1); the second carries the same cookies, with the access token expired, so the
storefront middleware refreshes the session while the request comes from UA 2. The Active sessions
page and the gateway's ListSessions are the oracles for the persisted device / IP / last_seen.
"""

from __future__ import annotations



from config.settings import get_settings
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _ex(world: World) -> dict:
    return world.state.extra
















