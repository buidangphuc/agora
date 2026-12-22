"""Extra session-revocation steps (area c2): sid binding and denylist expiry."""

from __future__ import annotations

from pytest_bdd import then, when

from config.settings import get_settings
from src.api.services import AuthService, SessionService
from tests.e2e.flows import session_id_of
from tests.e2e.support.world import World

SETTINGS = get_settings()


@when("the buyer logs in directly at the gateway")
def c2_login_directly(world: World) -> None:
    extra = world.state.extra
    token = AuthService().login(extra["username"], extra["password"])
    assert token, "login returned no token"
    extra["login_token"] = token


@then("the token's sid equals the id of a session ListSessions returns for the buyer")
def c2_sid_is_listed(world: World) -> None:
    token = world.state.extra["login_token"]
    sid = session_id_of(token)
    assert sid, "the user token carries no sid claim"
    svc = SessionService(token=token)
    try:
        listed = {s["id"] for s in svc.list_sessions()}
    finally:
        svc.close()
    assert sid in listed, f"sid {sid} is not among the buyer's sessions {listed}"
