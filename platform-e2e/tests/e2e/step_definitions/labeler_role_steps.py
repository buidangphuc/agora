"""identity/labeler_role.feature (change eval-labeler-role, capability identity-labeler-role).

CreateLabeler and GetUserConsent are called on team-identity over internal gRPC (grpcurl on the stack
network, principal in `x-principal-*` metadata); Register, Login, ChangePassword, RefreshSession, ListUsers
and QueryAuditLog go through the gateway. See `labeler_role_support` for the reads that go around the edge.
"""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import audit_support as aud
from tests.e2e.support import labeler_role_support as lr
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

NEW_PASSWORD = "Lbl-new-pass-1"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("lr", {"users": {}, "principals": {}})


def _admin_token(world: World) -> str:
    x = _x(world)
    if "admin_token" not in x:
        x["admin_token"] = ue.admin_token(world)
    return x["admin_token"]


def _admin_principal(world: World) -> lr.Principal:
    return lr.principal_of(_admin_token(world))


def _create(world: World, username: str | None = None) -> dict:
    name = username or lr.fresh_username()
    code, data = lr.create_labeler(_admin_principal(world), name)
    assert code == "ok", f"CreateLabeler({name}) -> {code}: {str(data)[:300]}"
    return {
        "username": name,
        "id": data["userId"],
        "otp": data["oneTimePassword"],
        "password": data["oneTimePassword"],
    }


def _replace_password(user: dict) -> None:
    first = lr.gw_login(user["username"], user["otp"])
    assert (
        first["status"] == 200
    ), f"first login failed: {first['status']} {first['resp'].text[:300]}"
    resp = lr.change_password(first["token"], user["id"], user["otp"], NEW_PASSWORD)
    assert resp.status_code == 200, f"ChangePassword failed: {resp.status_code} {resp.text[:300]}"
    user["password"] = NEW_PASSWORD


def _ready_labeler(world: World) -> dict:
    x = _x(world)
    if "ready_labeler" not in x:
        user = _create(world)
        _replace_password(user)
        again = lr.gw_login(user["username"], user["password"])
        assert again["status"] == 200, again["resp"].text[:300]
        user["token"] = again["token"]
        x["ready_labeler"] = user
    return x["ready_labeler"]


def _principal(world: World, who: str) -> lr.Principal | None:
    x = _x(world)
    if who == "anonymous":
        return None
    if who in lr.SERVICE_PRINCIPALS:
        return lr.SERVICE_PRINCIPALS[who]
    if who == "admin":
        return _admin_principal(world)
    if who == "labeler":
        return lr.principal_of(_ready_labeler(world)["token"])
    if who in ("buyer", "seller"):
        key = f"principal_{who}"
        if key not in x:
            x[key] = ue.register_user(who, f"lr_{who}")
        return lr.principal_of(x[key]["token"])
    raise AssertionError(f"unknown principal {who!r}")


def _named(world: World, name: str) -> dict:
    return _x(world)["users"][name]


def _snapshot(world: World) -> None:
    x = _x(world)
    x["labelers_before"] = lr.labeler_row_count()
    try:
        x["audit_before"] = lr.all_labeler_create_count(world)
    except aud.AuditUnavailable:
        x["audit_before"] = None
    x["call_epoch"] = time.time() - 1


def _call_create(world: World, who: str, username: str) -> None:
    x = _x(world)
    principal = _principal(world, who)
    _snapshot(world)
    x["username"] = username
    x["code"], x["data"] = lr.create_labeler(principal, username)
    if x["code"] == "ok":
        x["created"] = {
            "username": username,
            "id": x["data"].get("userId", ""),
            "otp": x["data"].get("oneTimePassword", ""),
            "password": x["data"].get("oneTimePassword", ""),
        }


def _scopes_empty(token: str) -> bool:
    return not lr.scopes_of(token)


def _must_change(res: dict) -> bool:
    return bool(res.get("must_change"))


# ── registration and role tokens ─────────────────────────────────────────────
@then(parsers.parse('the token scopes equal "{scopes}"'))
def scopes_equal(world: World, scopes: str) -> None:
    assert sorted(lr.scopes_of(_x(world)["login"]["token"])) == sorted(scopes.split(","))


# ── CreateLabeler ────────────────────────────────────────────────────────────
@when(parsers.parse('the "{who}" principal calls CreateLabeler with a fresh username'))
def call_with_fresh_username(world: World, who: str) -> None:
    _call_create(world, who, lr.fresh_username())


@given(parsers.parse('a labeler "{name}" created by the admin'))
def given_named_labeler(world: World, name: str) -> None:
    _x(world)["users"][name] = _create(world)


@then("the call succeeds with a non-empty user_id and one_time_password")
def call_succeeds(world: World) -> None:
    x = _x(world)
    assert x["code"] == "ok", f"{x['code']}: {str(x['data'])[:300]}"
    assert x["data"].get("userId") and x["data"].get("oneTimePassword"), x["data"]


@then(
    parsers.parse(
        'ListUsers by that username returns exactly 1 user with roles "{roles}" and status ACTIVE'
    )
)
def listed_user(world: World, roles: str) -> None:
    x = _x(world)
    users = lr.users_by_name(_admin_token(world), x["username"])
    assert len(users) == 1, users
    assert lr.role_names(users[0]) == roles.split(","), users[0]
    assert "ACTIVE" in str(users[0].get("status", "")).upper(), users[0]


@then(parsers.parse("the call fails {code}"))
def call_fails(world: World, code: str) -> None:
    assert _x(world)["code"] == code.lower(), f"{_x(world)['code']}: {str(_x(world)['data'])[:300]}"


@then("no account exists for that username and no labeler row was added")
def nothing_created(world: World) -> None:
    x = _x(world)
    assert lr.users_by_name(_admin_token(world), x["username"]) == []
    assert lr.labeler_row_count() == x["labelers_before"]


@then("no one-time password was returned")
def no_otp(world: World) -> None:
    x = _x(world)
    assert x["code"] != "ok", x
    assert "oneTimePassword" not in str(x["data"]), x["data"]


@then("the call is refused")
def refused(world: World) -> None:
    assert _x(world)["become_resp"].status_code >= 400, _x(world)["become_resp"].text[:300]


# ── forced change ────────────────────────────────────────────────────────────
@when(parsers.parse('"{name}" logs in with the one-time password'))
@given(parsers.parse('"{name}" logged in with the one-time password'))
def login_with_otp(world: World, name: str) -> None:
    user = _named(world, name)
    res = lr.gw_login(user["username"], user["otp"])
    assert (
        res["status"] == 200
    ), f"Login with the one-time password: {res['status']} {res['resp'].text[:300]}"
    user.update(token=res["token"], refresh=res["refresh"])
    _x(world)["login"] = res


@then("the AuthResult has must_change_password true")
def flag_true(world: World) -> None:
    assert _must_change(_x(world)["login"])


@then(parsers.parse('the token carries an empty scope list and no "{scope}"'))
def empty_scope_list(world: World, scope: str) -> None:
    token = _x(world)["login"]["token"]
    assert _scopes_empty(token) and scope not in lr.scopes_of(token)


@when(parsers.parse('"{name}" changes the password to a valid new one'))
def change_valid(world: World, name: str) -> None:
    user = _named(world, name)
    resp = lr.change_password(user["token"], user["id"], user["otp"], NEW_PASSWORD)
    _x(world)["change_resp"] = resp
    if resp.status_code == 200:
        user["password"] = NEW_PASSWORD


@then("the ChangePassword call succeeds")
def change_ok(world: World) -> None:
    resp = _x(world)["change_resp"]
    assert resp.status_code == 200, f"{resp.status_code} {resp.text[:300]}"


@then(parsers.parse('a following Login of "{name}" returns must_change_password false'))
def following_login(world: World, name: str) -> None:
    user = _named(world, name)
    res = lr.gw_login(user["username"], user["password"])
    assert res["status"] == 200, res["resp"].text[:300]
    assert not _must_change(res)


@when(parsers.parse('"{name}" logs in with the new password'))
def login_with_new(world: World, name: str) -> None:
    user = _named(world, name)
    res = lr.gw_login(user["username"], user["password"])
    assert res["status"] == 200, res["resp"].text[:300]
    _x(world)["login"] = res


@then("the AuthResult has must_change_password false")
def flag_false(world: World) -> None:
    assert not _must_change(_x(world)["login"])


@then("logging in with the one-time password fails unauthenticated")
def otp_login_fails(world: World) -> None:
    users = [u for u in _x(world)["users"].values() if "otp" in u]
    assert users, "no labeler in scenario"
    res = lr.gw_login(users[-1]["username"], users[-1]["otp"])
    assert (
        res["status"] != 200 and res["code"] == "unauthenticated"
    ), f"{res['status']} {res['code']}"


# ── audit ────────────────────────────────────────────────────────────────────
@then("team-audit holds exactly 1 labeler.create event for the new user id within 5 seconds")
def one_audit_event(world: World) -> None:
    x = _x(world)
    assert x["code"] == "ok", x
    uid = x["created"]["id"]
    found = ue.wait_until(lambda: lr.labeler_create_events(world, uid), 5.0, 0.5) or []
    assert len(found) == 1, found
    x["event"] = found[0]


@then('that event has target_type "user", the admin as actor and the new user id as target')
def audit_event_fields(world: World) -> None:
    x = _x(world)
    ev = x["event"]
    assert ev.get("action") == "labeler.create", ev
    assert (ev.get("targetType") or ev.get("target_type")) == "user", ev
    assert (ev.get("targetId") or ev.get("target_id")) == x["created"]["id"], ev
    assert (ev.get("actorId") or ev.get("actor_id")) == ue.user_id_of(_admin_token(world)), ev


@given("team-audit is stopped")
def stop_audit(world: World) -> None:
    aud.stop_audit(world)


# ── consent read ─────────────────────────────────────────────────────────────
def _consent(world: World, who: str, user_id: str, purpose: str) -> tuple[str, dict]:
    x = _x(world)
    x["principal"] = who
    return lr.get_user_consent(_principal(world, who), user_id, f"CONSENT_PURPOSE_{purpose}")


# ── service-only scopes ──────────────────────────────────────────────────────
# ── non-gating NFR ───────────────────────────────────────────────────────────
