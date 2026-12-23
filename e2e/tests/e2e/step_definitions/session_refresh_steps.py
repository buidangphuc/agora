"""Session refresh (change: identity-session-refresh), driven through the gateway only.

AuthService.RefreshSession is public: calls carry no Authorization header. Responses are
Connect JSON (`result.token`, `result.refreshToken`, `result.refreshExpiresAt`); failures are
HTTP 401 with Connect code `unauthenticated`.
"""

from __future__ import annotations

import re
import time
from datetime import datetime, timezone

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import AuthService, SessionService
from src.constants import gateway_endpoints as ep
from src.utils import data as fake
from tests.e2e.flows import session_id_of
from tests.e2e.support.world import World

SETTINGS = get_settings()

AUTH_REFRESH = "/platform.identity.v1.AuthService/RefreshSession"
THIRTY_DAYS_S = 30 * 24 * 3600
TOLERANCE_S = 5
TOKEN_RE = re.compile(r"^[A-Za-z0-9_-]{43}$")


def _post(endpoint: str, body: dict, token: str | None = None) -> httpx.Response:
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    return httpx.post(
        f"{SETTINGS.gateway_url.rstrip('/')}{endpoint}", json=body, headers=headers, timeout=15
    )


def _refresh(refresh_token: str) -> httpx.Response:
    return _post(AUTH_REFRESH, {"refreshToken": refresh_token})


def _result(resp: httpx.Response) -> dict:
    assert resp.status_code == 200, f"expected 200, got {resp.status_code}: {resp.text[:300]}"
    return resp.json().get("result") or {}


def _expires_in_s(result: dict) -> float:
    raw = result.get("refreshExpiresAt")
    assert raw, f"refreshExpiresAt missing: {result}"
    when = datetime.fromisoformat(raw.replace("Z", "+00:00"))
    return (when - datetime.now(timezone.utc)).total_seconds()


def _assert_30_days(result: dict) -> None:
    left = _expires_in_s(result)
    assert abs(left - THIRTY_DAYS_S) <= TOLERANCE_S, f"refresh expiry is {left}s away"


def _assert_unauthenticated(resp: httpx.Response) -> None:
    assert resp.status_code == 401, f"expected 401, got {resp.status_code}: {resp.text[:300]}"
    assert resp.json().get("code") == "unauthenticated", resp.text[:300]


def _new_buyer(world: World) -> tuple[str, str]:
    username = fake.unique_username("refresh")
    world.state.extra["username"] = username
    world.state.extra["password"] = SETTINGS.seed_password
    return username, SETTINGS.seed_password


def _login_raw(world: World) -> dict:
    extra = world.state.extra
    resp = _post(ep.AUTH_LOGIN, {"username": extra["username"], "password": extra["password"]})
    return _result(resp)


@given("a registered buyer")
def registered_buyer(world: World) -> None:
    username, password = _new_buyer(world)
    assert AuthService().register(username, password, "buyer")


@given("a buyer who has logged in and holds a refresh token")
def logged_in_with_refresh(world: World) -> None:
    username, password = _new_buyer(world)
    assert AuthService().register(username, password, "buyer")
    result = _login_raw(world)
    refresh = result.get("refreshToken", "")
    assert refresh, f"login returned no refreshToken: {result}"
    world.state.extra.update(
        access_token=result["token"],
        sid=session_id_of(result["token"]),
        refresh_chain=[refresh],
    )


@given("a buyer signed in on a second device and holding a refresh token on the first")
def two_devices(world: World) -> None:
    logged_in_with_refresh(world)
    other = _login_raw(world)
    world.state.extra["second_token"] = other["token"]


def _do_refresh(world: World, token: str) -> httpx.Response:
    resp = _refresh(token)
    world.state.extra["last_response"] = resp
    return resp


def _rotate(world: World) -> None:
    extra = world.state.extra
    result = _result(_do_refresh(world, extra["refresh_chain"][-1]))
    assert result.get("refreshToken"), f"rotation returned no refresh token: {result}"
    extra["refresh_chain"].append(result["refreshToken"])
    extra["last_result"] = result


@when("the buyer refreshes with the current refresh token")
@when("the buyer refreshes with the latest refresh token")
def refresh_current(world: World) -> None:
    extra = world.state.extra
    resp = _do_refresh(world, extra["refresh_chain"][-1])
    if resp.status_code == 200:
        result = resp.json().get("result") or {}
        extra["last_result"] = result
        if result.get("refreshToken"):
            extra["refresh_chain"].append(result["refreshToken"])


@when(parsers.parse("the buyer refreshes {n:d} times in sequence"))
def refresh_n(world: World, n: int) -> None:
    for _ in range(n):
        _rotate(world)


@when(parsers.parse("{seconds:d} seconds pass"))
def wait(seconds: int) -> None:
    time.sleep(seconds)


@when("the buyer replays the first refresh token immediately")
@when("the buyer replays the first refresh token")
def replay_first(world: World) -> None:
    resp = _do_refresh(world, world.state.extra["refresh_chain"][0])
    if resp.status_code == 200:
        world.state.extra["last_result"] = resp.json().get("result") or {}


@then("the refresh returns an access token for the original session id")
def access_same_sid(world: World) -> None:
    extra = world.state.extra
    assert session_id_of(extra["last_result"]["token"]) == extra["sid"]


@then("the refresh returns a different refresh token expiring in 30 days")
def new_refresh(world: World) -> None:
    extra = world.state.extra
    result = extra["last_result"]
    assert result["refreshToken"] not in extra["refresh_chain"][:-1]
    assert TOKEN_RE.match(result["refreshToken"])
    _assert_30_days(result)


@then("the refresh needed no Authorization header")
def anonymous_call(world: World) -> None:
    # _refresh() never sets Authorization; a 200 therefore proves RefreshSession is public.
    assert world.state.extra["last_response"].status_code == 200


@then("the refresh is rejected as unauthenticated")
def rejected(world: World) -> None:
    _assert_unauthenticated(world.state.extra["last_response"])


@then("the latest refresh token is rejected as unauthenticated")
def latest_rejected(world: World) -> None:
    _assert_unauthenticated(_refresh(world.state.extra["refresh_chain"][-1]))


@then("the first device's session is not active in the second device's session list")
def session_gone(world: World) -> None:
    extra = world.state.extra
    svc = SessionService(token=extra["second_token"])
    try:
        mine = [s for s in svc.list_sessions() if s["id"] == extra["sid"]]
    finally:
        svc.close()
    assert not mine or all(s.get("revoked") for s in mine), mine
