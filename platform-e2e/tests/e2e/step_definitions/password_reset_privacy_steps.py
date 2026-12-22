"""Password reset privacy and session revocation on password change (change: identity-session-integrity).

The gateway does not route RequestPasswordReset, so it is driven with `grpcurl` against team-identity
from a throwaway container on the stack network (public RPC, no principal headers). Login, ChangePassword
and RefreshSession go through the gateway; ChangePassword needs the caller's bearer token. Gateway
responses are Connect JSON (`result.*`); failures are HTTP 401 with code `unauthenticated`.
"""

from __future__ import annotations

import base64
import json
import uuid

import httpx
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import AuthService
from src.constants import gateway_endpoints as ep
from src.utils import data as fake
from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import plp_stack as stack
from tests.e2e.support.world import World

SETTINGS = get_settings()

AUTH = "/platform.identity.v1.AuthService/"
REQUEST_RESET = "platform.identity.v1.AuthService/RequestPasswordReset"
CHANGE_PASSWORD = AUTH + "ChangePassword"
REFRESH = AUTH + "RefreshSession"
FRESH_PASSWORD = f"Pw-{uuid.uuid4().hex[:12]}-X9"


def _post(endpoint: str, body: dict, token: str | None = None) -> httpx.Response:
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    return httpx.post(
        f"{SETTINGS.gateway_url.rstrip('/')}{endpoint}", json=body, headers=headers, timeout=15
    )


def _subject(token: str) -> str:
    part = token.split(".")[1]
    part += "=" * (-len(part) % 4)
    return json.loads(base64.urlsafe_b64decode(part))["sub"]


def _login(username: str, password: str) -> dict:
    resp = _post(ep.AUTH_LOGIN, {"username": username, "password": password})
    assert resp.status_code == httpx.codes.OK, f"login {resp.status_code}: {resp.text[:300]}"
    return resp.json().get("result") or {}


def _reset_answer(world: World, key: str, username: str) -> None:
    proc = stack.docker(
        "run", "--rm", "--network", stack.stack_network(),
        "-v", f"{ev.repo_root() / 'team-identity' / 'proto'}:/proto:ro",
        ev.grpcurl_image(), "-plaintext", "-emit-defaults", "-import-path", "/proto",
        "-proto", "platform/identity/v1/identity.proto",
        "-d", json.dumps({"username": username}),
        f"{stack.container_name('team-identity')}:50053", REQUEST_RESET,
        check=False, timeout=120,
    )  # fmt: skip
    assert proc.returncode == 0, f"RequestPasswordReset failed: {(proc.stderr + proc.stdout)[:300]}"
    world.state.extra[key] = json.loads(proc.stdout)


@given("a registered buyer")
def registered_buyer(world: World) -> None:
    username = fake.unique_username("resetpriv")
    password = SETTINGS.seed_password
    assert AuthService().register(username, password, "buyer"), "registration returned no token"
    world.state.extra.update(username=username, password=password)


@given("a buyer signed in on two sessions each holding a refresh token")
def buyer_on_two_sessions(world: World) -> None:
    registered_buyer(world)
    extra = world.state.extra
    first = _login(extra["username"], extra["password"])
    second = _login(extra["username"], extra["password"])
    for result in (first, second):
        assert result.get("token") and result.get("refreshToken"), result.keys()
    extra.update(first=first, second=second)


@when("a password reset is requested from the identity service for an unknown username")
def reset_unknown(world: World) -> None:
    _reset_answer(world, "unknown_answer", fake.unique_username("nobody"))


@when("a password reset is requested from the identity service for the registered buyer")
def reset_known(world: World) -> None:
    _reset_answer(world, "known_answer", world.state.extra["username"])


@then("both password reset answers succeed with the same shape")
def same_shape(world: World) -> None:
    extra = world.state.extra
    unknown, known = extra["unknown_answer"], extra["known_answer"]
    assert int(unknown.get("expiresAt") or 0) > 0, f"unknown answer has no expiry: {sorted(unknown)}"
    assert int(known.get("expiresAt") or 0) > 0, f"known answer has no expiry: {sorted(known)}"
    assert set(unknown) <= set(known) | {"resetToken"}, (sorted(unknown), sorted(known))


@then("the unknown username answer carries no reset token")
def unknown_has_no_token(world: World) -> None:
    assert not world.state.extra["unknown_answer"].get(
        "resetToken"
    ), "an unknown username must never receive a reset token"


@when("the buyer changes the password from the first session")
def change_password(world: World) -> None:
    extra = world.state.extra
    token = extra["first"]["token"]
    resp = _post(
        CHANGE_PASSWORD,
        {
            "userId": _subject(token),
            "oldPassword": extra["password"],
            "newPassword": FRESH_PASSWORD,
        },
        token,
    )
    assert (
        resp.status_code == httpx.codes.OK
    ), f"ChangePassword {resp.status_code}: {resp.text[:300]}"


@then("refreshing with the second session's refresh token is rejected as unauthenticated")
def second_refresh_rejected(world: World) -> None:
    resp = _post(REFRESH, {"refreshToken": world.state.extra["second"]["refreshToken"]})
    assert resp.status_code == httpx.codes.UNAUTHORIZED, f"{resp.status_code}: {resp.text[:300]}"
    assert resp.json().get("code") == "unauthenticated", resp.text[:300]


@then("refreshing with the first session's refresh token still succeeds")
def first_refresh_succeeds(world: World) -> None:
    resp = _post(REFRESH, {"refreshToken": world.state.extra["first"]["refreshToken"]})
    assert resp.status_code == httpx.codes.OK, f"{resp.status_code}: {resp.text[:300]}"
    assert (resp.json().get("result") or {}).get("token"), resp.text[:300]
