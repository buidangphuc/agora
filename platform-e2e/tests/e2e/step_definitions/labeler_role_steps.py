"""identity/labeler_role.feature (change eval-labeler-role, capability identity-labeler-role).

CreateLabeler and GetUserConsent are called on team-identity over internal gRPC (grpcurl on the stack
network, principal in `x-principal-*` metadata); Register, Login, ChangePassword, RefreshSession, ListUsers
and QueryAuditLog go through the gateway. See `labeler_role_support` for the reads that go around the edge.
"""

from __future__ import annotations

import json
import time
import uuid

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import legal_versions as legal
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
@when(parsers.re(r'a visitor registers with role "(?P<role>.*)" and the current legal versions'))
def register_with_role(world: World, role: str) -> None:
    from src.utils import data as fake

    x = _x(world)
    username = fake.unique_username("lr_reg")
    resp = ue.call(
        ue.REGISTER,
        {
            "username": username,
            "password": get_settings().seed_password,
            "role": role,
            **legal.versions(),
        },
    )
    assert (
        resp.status_code == 200
    ), f"Register(role={role!r}) -> {resp.status_code} {resp.text[:300]}"
    x["registered"] = {"username": username, "password": get_settings().seed_password}


@then(parsers.parse('the created account has the roles "{roles}" only'))
def created_roles(world: World, roles: str) -> None:
    users = lr.users_by_name(_admin_token(world), _x(world)["registered"]["username"])
    assert len(users) == 1, users
    assert sorted(lr.role_names(users[0])) == sorted(roles.split(",")), users[0]


@then(parsers.parse('a Login token for that account carries no "{scope}" scope'))
def registered_token_no_scope(world: World, scope: str) -> None:
    reg = _x(world)["registered"]
    res = lr.gw_login(reg["username"], reg["password"])
    assert res["status"] == 200, res["resp"].text[:300]
    assert scope not in lr.scopes_of(res["token"]), lr.scopes_of(res["token"])


@given("a labeler who has replaced the one-time password")
def given_ready_labeler(world: World) -> None:
    _ready_labeler(world)


@when("that labeler logs in with the new password")
def ready_labeler_logs_in(world: World) -> None:
    user = _ready_labeler(world)
    res = lr.gw_login(user["username"], user["password"])
    assert res["status"] == 200, res["resp"].text[:300]
    _x(world)["login"] = res


@then(parsers.parse('the token scopes equal "{scopes}"'))
def scopes_equal(world: World, scopes: str) -> None:
    assert sorted(lr.scopes_of(_x(world)["login"]["token"])) == sorted(scopes.split(","))


@then(parsers.parse('the token scopes contain none of "{scopes}"'))
def scopes_contain_none(world: World, scopes: str) -> None:
    held = set(lr.scopes_of(_x(world)["login"]["token"]))
    assert not held & set(scopes.split(",")), held


@when("the seeded admin logs in")
def seeded_admin_logs_in(world: World) -> None:
    _x(world)["login"] = {"token": _admin_token(world)}


@then(parsers.parse('the token scopes include "{scopes}"'))
def scopes_include(world: World, scopes: str) -> None:
    held = set(lr.scopes_of(_x(world)["login"]["token"]))
    assert set(scopes.split(",")) <= held, held


@when("a buyer and a seller each log in")
def buyer_and_seller_log_in(world: World) -> None:
    x = _x(world)
    x["tokens"] = [
        ue.register_user("buyer", "lr_b")["token"],
        ue.register_user("seller", "lr_s")["token"],
    ]


@then(parsers.parse('neither token contains "{a}" or "{b}"'))
def neither_token_contains(world: World, a: str, b: str) -> None:
    for token in _x(world)["tokens"]:
        held = set(lr.scopes_of(token))
        assert a not in held and b not in held, held


@given("a second admin who holds a refresh token")
def second_admin(world: World) -> None:
    _x(world)["second_admin"] = ue.register_second_admin()


@when("that admin account is marked deleted and the session is refreshed")
def deleted_admin_refresh(world: World) -> None:
    x = _x(world)
    admin = x["second_admin"]
    assert admin["refresh"], "the promoted admin has no refresh token"
    lr.mark_deleted(admin["id"])
    x["refresh_resp"] = lr.refresh_session(admin["refresh"])


@then(
    parsers.parse(
        'the refresh is refused or the new token has neither "{a}" nor "{b}" and no scope at all'
    )
)
def deleted_admin_no_scopes(world: World, a: str, b: str) -> None:
    resp = _x(world)["refresh_resp"]
    if resp.status_code != 200:
        assert resp.status_code in (401, 403), f"{resp.status_code} {resp.text[:300]}"
        return
    token = ue.body_of(resp).get("token", "")
    held = lr.scopes_of(token) if token else []
    assert a not in held and b not in held and not held, held


@when("a buyer, a seller and the seeded admin each log in")
def all_three_log_in(world: World) -> None:
    x = _x(world)
    from src.utils import get_test_data_manager

    seeded = get_test_data_manager().get_user_by_role("admin")
    x["results"] = [
        lr.gw_login(ue.register_user("buyer", "lr_b")["username"], get_settings().seed_password),
        lr.gw_login(ue.register_user("seller", "lr_s")["username"], get_settings().seed_password),
        lr.gw_login(seeded.username, seeded.password),
    ]


@then("each AuthResult has must_change_password false")
def each_flag_false(world: World) -> None:
    for res in _x(world)["results"]:
        assert res["status"] == 200, res["resp"].text[:300]
        assert not _must_change(res)


# ── CreateLabeler ────────────────────────────────────────────────────────────
@when(parsers.parse('the "{who}" principal calls CreateLabeler with a fresh username'))
def call_with_fresh_username(world: World, who: str) -> None:
    _call_create(world, who, lr.fresh_username())


@when(parsers.parse('the "{who}" principal calls CreateLabeler with the username of "{name}"'))
def call_with_existing_username(world: World, who: str, name: str) -> None:
    _call_create(world, who, _named(world, name)["username"])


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


@when(parsers.parse('the "{who}" principal creates two labelers in a row'))
def create_two(world: World, who: str) -> None:
    x = _x(world)
    first = lr.create_labeler(_principal(world, who), lr.fresh_username())
    second = lr.create_labeler(_principal(world, who), lr.fresh_username())
    assert first[0] == "ok" and second[0] == "ok", (first, second)
    x["otps"] = [first[1]["oneTimePassword"], second[1]["oneTimePassword"]]


@then("both one-time passwords match 22 base64url characters")
def otp_shape(world: World) -> None:
    for otp in _x(world)["otps"]:
        assert lr.OTP_SHAPE.match(otp), otp


@then("the two one-time passwords differ")
def otps_differ(world: World) -> None:
    a, b = _x(world)["otps"]
    assert a != b


@when("the admin reads that user through ListUsers and the database row")
def read_back(world: World) -> None:
    x = _x(world)
    assert x["code"] == "ok", x
    resp = ue.list_users(_admin_token(world), x["username"])
    assert resp.status_code == 200, resp.text[:300]
    x["list_text"] = resp.text
    x["row_text"] = lr.user_row_text(x["created"]["id"])


@then("no ListUsers payload or users column contains the one-time password")
def otp_not_stored(world: World) -> None:
    x = _x(world)
    otp = x["created"]["otp"]
    assert otp not in x["list_text"] and otp not in x["row_text"]


@then("the stored credential is a hash different from the one-time password")
def stored_hash(world: World) -> None:
    x = _x(world)
    stored = lr.password_hash(x["created"]["id"])
    assert stored and stored != x["created"]["otp"] and x["created"]["otp"] not in stored
    assert len(stored) > 22, stored


@then(parsers.parse("0 team-identity log lines since the call contain the one-time password"))
def otp_not_logged(world: World) -> None:
    x = _x(world)
    assert x["code"] == "ok", x
    logs = lr.identity_logs_since(x["call_epoch"])
    assert x["created"]["otp"] not in logs


@then(parsers.parse("the call fails {code}"))
def call_fails(world: World, code: str) -> None:
    assert _x(world)["code"] == code.lower(), f"{_x(world)['code']}: {str(_x(world)['data'])[:300]}"


@then("no account exists for that username and no labeler row was added")
def nothing_created(world: World) -> None:
    x = _x(world)
    assert lr.users_by_name(_admin_token(world), x["username"]) == []
    assert lr.labeler_row_count() == x["labelers_before"]


@then("no labeler.create audit entry was added")
def no_audit_added(world: World) -> None:
    x = _x(world)
    assert lr.all_labeler_create_count(world) == x["audit_before"]


@when("a buyer calls the gateway route CreateLabeler with a fresh username")
def gateway_buyer_create(world: World) -> None:
    x = _x(world)
    _snapshot(world)
    x["username"] = lr.fresh_username()
    buyer = ue.register_user("buyer", "lr_gwb")
    x["gw_resp"] = ue.call(
        f"{ue.IDENTITY}.AccountAdminService/CreateLabeler",
        {"username": x["username"]},
        buyer["token"],
    )


@then(parsers.parse("the gateway call fails {code}"))
def gateway_call_fails(world: World, code: str) -> None:
    resp = _x(world)["gw_resp"]
    assert lr.connect_code(resp) == code, f"{resp.status_code} {resp.text[:300]}"


@then("no one-time password was returned")
def no_otp(world: World) -> None:
    x = _x(world)
    assert x["code"] != "ok", x
    assert "oneTimePassword" not in str(x["data"]), x["data"]


@then(
    parsers.parse(
        '"{name}" still has the roles "{roles}" and its one-time password still only allows ChangePassword'
    )
)
def dup_unchanged(world: World, name: str, roles: str) -> None:
    user = _named(world, name)
    users = lr.users_by_name(_admin_token(world), user["username"])
    assert len(users) == 1 and lr.role_names(users[0]) == roles.split(","), users
    res = lr.gw_login(user["username"], user["otp"])
    assert res["status"] == 200 and _must_change(res) and _scopes_empty(res["token"]), res[
        "resp"
    ].text[:300]


@when(parsers.parse('the "{who}" principal calls CreateLabeler with each of "", "Bad Name", "ab"'))
def call_with_invalid(world: World, who: str) -> None:
    x = _x(world)
    _snapshot(world)
    x["codes"] = [lr.create_labeler(_principal(world, who), n)[0] for n in ("", "Bad Name", "ab")]


@then("every call fails INVALID_ARGUMENT")
def every_invalid(world: World) -> None:
    assert _x(world)["codes"] == ["invalid_argument"] * 3, _x(world)["codes"]


@then('no labeler row was added and no user named "Bad Name" or "ab" exists')
def none_added(world: World) -> None:
    x = _x(world)
    assert lr.labeler_row_count() == x["labelers_before"]
    for name in ("Bad Name", "ab"):
        assert lr.users_by_name(_admin_token(world), name) == []


@when(
    parsers.parse(
        'the "{who}" principal calls CreateLabeler with usernames of exactly 3, 64 and 65 characters'
    )
)
def call_boundaries(world: World, who: str) -> None:
    x = _x(world)
    _snapshot(world)
    admin = _principal(world, who)
    x["short"] = lr.short_username(world, admin)
    long64 = lr.long_username(64)
    long65 = lr.long_username(65)
    x["long64"] = (long64, *lr.create_labeler(admin, long64))
    x["long65"] = (long65, *lr.create_labeler(admin, long65))


@then("the 3 and 64 character calls succeed")
def boundaries_succeed(world: World) -> None:
    x = _x(world)
    assert x["short"][0] == "ok", x["short"]
    assert x["long64"][1] == "ok", x["long64"]


@then("the 65 character call fails INVALID_ARGUMENT and no such user exists")
def boundary_too_long(world: World) -> None:
    name, code, _ = _x(world)["long65"]
    assert code == "invalid_argument", code
    assert lr.users_by_name(_admin_token(world), name) == []


@given("a UserRegistered tap on the identity topic")
def registered_tap(world: World) -> None:
    tap = lr.RegisteredTap()
    _x(world)["tap"] = tap
    world.add_cleanup(tap.close)


@then("the new user has 0 legal-acceptance rows and 0 consent rows")
def no_acceptance_rows(world: World) -> None:
    x = _x(world)
    assert x["code"] == "ok", x
    assert lr.acceptance_row_count(x["created"]["id"]) == 0


@then("0 UserRegistered events for that user id appear within 10 seconds")
def no_registered_event(world: World) -> None:
    x = _x(world)
    assert x["code"] == "ok", x
    assert x["tap"].collect(x["created"]["id"], 10.0) == []


@when("that labeler calls BecomeSeller")
def labeler_becomes_seller(world: World) -> None:
    x = _x(world)
    token = _ready_labeler(world)["token"]
    x["become_resp"] = ue.call(f"{ue.IDENTITY}.AuthService/BecomeSeller", {}, token)


@then("the call is refused")
def refused(world: World) -> None:
    assert _x(world)["become_resp"].status_code >= 400, _x(world)["become_resp"].text[:300]


@then(parsers.parse('the labeler account still has the roles "{roles}"'))
def labeler_roles(world: World, roles: str) -> None:
    users = lr.users_by_name(_admin_token(world), _ready_labeler(world)["username"])
    assert len(users) == 1 and lr.role_names(users[0]) == roles.split(","), users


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


_OTHER_RPCS = {
    "ListSessions": f"{ue.IDENTITY}.SessionService/ListSessions",
    "ListMyConsents": f"{ue.IDENTITY}.PrivacyService/ListMyConsents",
    "ListUsers": f"{ue.IDENTITY}.AccountAdminService/ListUsers",
}


@when(
    parsers.parse(
        '"{name}" calls ListSessions, ListMyConsents and ListUsers with the restricted token'
    )
)
def other_rpcs(world: World, name: str) -> None:
    token = _named(world, name)["token"]
    _x(world)["other"] = {k: ue.call(path, {}, token) for k, path in _OTHER_RPCS.items()}


@then("each call fails permission_denied")
def each_denied(world: World) -> None:
    for rpc, resp in _x(world)["other"].items():
        assert (
            lr.connect_code(resp) == "permission_denied"
        ), f"{rpc}: {resp.status_code} {resp.text[:200]}"


@when(
    parsers.parse('"{name}" refreshes the session and calls ListSessions with the refreshed token')
)
def refresh_and_call(world: World, name: str) -> None:
    x = _x(world)
    user = _named(world, name)
    resp = lr.refresh_session(user["refresh"])
    assert resp.status_code == 200, f"RefreshSession {resp.status_code} {resp.text[:300]}"
    body = ue.body_of(resp)
    user.update(token=body["token"], refresh=body.get("refreshToken", user["refresh"]))
    x["refreshed_token"] = body["token"]
    x["other"] = {"ListSessions": ue.call(_OTHER_RPCS["ListSessions"], {}, body["token"])}


@then("the refreshed token carries an empty scope list")
def refreshed_empty(world: World) -> None:
    assert _scopes_empty(_x(world)["refreshed_token"])


@then("the ListSessions call fails permission_denied")
def list_sessions_denied(world: World) -> None:
    resp = _x(world)["other"]["ListSessions"]
    assert lr.connect_code(resp) == "permission_denied", f"{resp.status_code} {resp.text[:200]}"


@when(parsers.parse('"{name}" changes the password to a valid new one'))
def change_valid(world: World, name: str) -> None:
    user = _named(world, name)
    resp = lr.change_password(user["token"], user["id"], user["otp"], NEW_PASSWORD)
    _x(world)["change_resp"] = resp
    if resp.status_code == 200:
        user["password"] = NEW_PASSWORD


@when(parsers.parse('"{name}" refreshes the session again'))
def refresh_again(world: World, name: str) -> None:
    x = _x(world)
    user = _named(world, name)
    resp = lr.refresh_session(user["refresh"])
    if resp.status_code != 200:
        fresh = lr.gw_login(user["username"], user["password"])
        assert fresh["status"] == 200, fresh["resp"].text[:300]
        resp = lr.refresh_session(fresh["refresh"])
    assert resp.status_code == 200, f"RefreshSession {resp.status_code} {resp.text[:300]}"
    x["refreshed_token"] = ue.body_of(resp)["token"]


@then(parsers.parse('the refreshed token scopes equal "{scopes}"'))
def refreshed_scopes(world: World, scopes: str) -> None:
    assert sorted(lr.scopes_of(_x(world)["refreshed_token"])) == sorted(scopes.split(","))


@given(parsers.parse('a signed-in buyer "{name}"'))
def given_buyer(world: World, name: str) -> None:
    _x(world)["users"][name] = ue.register_user("buyer", "lr_buyer")


@when(
    parsers.parse(
        '"{name}" calls ChangePassword for the user id of "{other}" with the correct password of "{other2}"'
    )
)
def change_for_other(world: World, name: str, other: str, other2: str) -> None:
    user, victim = _named(world, name), _named(world, other)
    _x(world)["change_resp"] = lr.change_password(
        user["token"], victim["id"], victim["password"], NEW_PASSWORD
    )


@then("the ChangePassword call fails permission_denied")
def change_denied(world: World) -> None:
    resp = _x(world)["change_resp"]
    assert lr.connect_code(resp) == "permission_denied", f"{resp.status_code} {resp.text[:300]}"


@then("the ChangePassword call fails invalid_argument")
def change_invalid(world: World) -> None:
    resp = _x(world)["change_resp"]
    assert lr.connect_code(resp) == "invalid_argument", f"{resp.status_code} {resp.text[:300]}"


@then("the ChangePassword call succeeds")
def change_ok(world: World) -> None:
    resp = _x(world)["change_resp"]
    assert resp.status_code == 200, f"{resp.status_code} {resp.text[:300]}"


@then(parsers.parse('"{name}" can still log in with the old password'))
def old_password_works(world: World, name: str) -> None:
    user = _named(world, name)
    res = lr.gw_login(user["username"], user["password"])
    assert res["status"] == 200, res["resp"].text[:300]


@then(parsers.parse('"{name}" still has the forced change flag'))
def flag_still_set(world: World, name: str) -> None:
    user = _named(world, name)
    res = lr.gw_login(user["username"], user["otp"])
    assert res["status"] == 200, res["resp"].text[:300]
    assert _must_change(res) and _scopes_empty(res["token"])


@then(parsers.parse('a following Login of "{name}" returns must_change_password false'))
def following_login(world: World, name: str) -> None:
    user = _named(world, name)
    res = lr.gw_login(user["username"], user["password"])
    assert res["status"] == 200, res["resp"].text[:300]
    assert not _must_change(res)


@when(
    parsers.parse(
        '"{name}" calls ChangePassword with the one-time password as both old and new password'
    )
)
def change_same(world: World, name: str) -> None:
    user = _named(world, name)
    _x(world)["change_resp"] = lr.change_password(
        user["token"], user["id"], user["otp"], user["otp"]
    )


@then(parsers.parse('the one-time password of "{name}" still only allows ChangePassword'))
def otp_only_change(world: World, name: str) -> None:
    user = _named(world, name)
    res = lr.gw_login(user["username"], user["otp"])
    assert res["status"] == 200 and _must_change(res), res["resp"].text[:300]
    resp = ue.call(_OTHER_RPCS["ListSessions"], {}, res["token"])
    assert lr.connect_code(resp) == "permission_denied", f"{resp.status_code} {resp.text[:200]}"


@when(parsers.parse('"{name}" calls ChangePassword with the new password "{new}"'))
def change_to(world: World, name: str, new: str) -> None:
    user = _named(world, name)
    _x(world)["change_resp"] = lr.change_password(user["token"], user["id"], user["otp"], new)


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


@then(
    parsers.parse(
        'the labeler.create event for the new user id names the role "{role}" in its metadata'
    )
)
def audit_names_role(world: World, role: str) -> None:
    x = _x(world)
    assert x["code"] == "ok", x
    uid = x["created"]["id"]
    found = ue.wait_until(lambda: lr.labeler_create_events(world, uid), 5.0, 0.5) or []
    assert len(found) == 1, found
    x["event"] = found[0]
    meta = json.dumps(found[0].get("metadata", found[0]))
    assert role in meta, meta


@then("that event contains neither the one-time password nor its hash")
def audit_no_secret(world: World) -> None:
    x = _x(world)
    dump = json.dumps(x["event"])
    assert x["created"]["otp"] not in dump
    assert lr.password_hash(x["created"]["id"]) not in dump


@given("team-audit is stopped")
def stop_audit(world: World) -> None:
    aud.stop_audit(world)


@given("the number of labeler.create events is recorded")
def record_audit_count(world: World) -> None:
    _x(world)["audit_before"] = lr.all_labeler_create_count(world)


@then("no new labeler.create event exists")
def no_new_event(world: World) -> None:
    assert lr.all_labeler_create_count(world) == _x(world)["audit_before"]


# ── consent read ─────────────────────────────────────────────────────────────
def _buyer_with_consent(world: World, name: str, *grants: bool) -> dict:
    user = ue.register_user("buyer", "lr_cons")
    for granted in grants:
        resp = lr.record_consent(user["token"], granted)
        assert resp.status_code == 200, f"RecordConsent {resp.status_code} {resp.text[:300]}"
    _x(world)["users"][name] = user
    return user


@given(parsers.parse('a buyer "{name}" whose latest ANALYTICS consent is granted'))
def buyer_granted(world: World, name: str) -> None:
    _buyer_with_consent(world, name, True)


@given(parsers.parse('a buyer "{name}" who granted ANALYTICS consent and then withdrew it'))
def buyer_withdrew(world: World, name: str) -> None:
    _buyer_with_consent(world, name, True, False)


@given(
    parsers.parse(
        'a buyer "{name}" with a granted then a withdrawn ANALYTICS record sharing one timestamp'
    )
)
def buyer_same_timestamp(world: World, name: str) -> None:
    user = _buyer_with_consent(world, name, True, False)
    lr.equalise_consent_timestamps(user["id"])


@given(parsers.parse('the account of "{name}" is marked deleted'))
def mark_user_deleted(world: World, name: str) -> None:
    lr.mark_deleted(_named(world, name)["id"])


def _consent(world: World, who: str, user_id: str, purpose: str) -> tuple[str, dict]:
    x = _x(world)
    x["principal"] = who
    return lr.get_user_consent(_principal(world, who), user_id, f"CONSENT_PURPOSE_{purpose}")


@when(parsers.parse('the "{who}" principal reads the {purpose} consent of "{name}"'))
def read_consent(world: World, who: str, purpose: str, name: str) -> None:
    x = _x(world)
    user = _named(world, name)
    if "token" in user:
        x["sessions_before"] = ue.active_session_count(user["token"])
    x["ccode"], x["cdata"] = _consent(world, who, user["id"], purpose)
    x.setdefault("calls", []).append((x["ccode"], x["cdata"]))


@when(parsers.parse('the "{who}" principal reads the {purpose} consent of an unknown user id'))
def read_consent_unknown(world: World, who: str, purpose: str) -> None:
    x = _x(world)
    x["ccode"], x["cdata"] = _consent(world, who, str(uuid.uuid4()), purpose)
    x.setdefault("calls", []).append((x["ccode"], x["cdata"]))


@then(parsers.parse("the response is granted {value}"))
def response_granted(world: World, value: str) -> None:
    x = _x(world)
    assert x["ccode"] == "ok", f"{x['ccode']}: {str(x['cdata'])[:300]}"
    assert x["cdata"].get("granted", False) is (value == "true"), x["cdata"]


@then(parsers.parse("the consent call fails {code}"))
def consent_fails(world: World, code: str) -> None:
    assert (
        _x(world)["ccode"] == code.lower()
    ), f"{_x(world)['ccode']}: {str(_x(world)['cdata'])[:300]}"


@then("both consent calls succeed with granted false")
def both_false(world: World) -> None:
    calls = _x(world)["calls"]
    assert len(calls) == 2, calls
    for code, data in calls:
        assert code == "ok", (code, str(data)[:300])
        assert data.get("granted", False) is False, data


@when(
    parsers.parse(
        'an external client claims service-team-eval in principal headers on the gateway route GetUserConsent for "{name}"'
    )
)
def gateway_spoof(world: World, name: str) -> None:
    x = _x(world)
    user = _named(world, name)
    url = (
        f"{get_settings().gateway_url.rstrip('/')}{ue.IDENTITY}.ConsentLookupService/GetUserConsent"
    )
    spoof = {
        "Content-Type": "application/json",
        "x-principal-id": "service-team-eval",
        "x-principal-type": "service",
        "x-principal-scopes": "consent.read",
    }
    body = {"userId": user["id"], "purpose": "CONSENT_PURPOSE_ANALYTICS"}
    x["spoof_anon"] = httpx.post(url, json=body, headers=spoof, timeout=20)
    x["spoof_buyer"] = httpx.post(
        url,
        json=body,
        headers={**spoof, "Authorization": f"bearer {ue.register_user('buyer', 'lr_sp')['token']}"},
        timeout=20,
    )


@then(
    "without a token the gateway call fails unauthenticated and with a buyer token it fails permission_denied"
)
def spoof_codes(world: World) -> None:
    x = _x(world)
    assert (
        lr.connect_code(x["spoof_anon"]) == "unauthenticated"
    ), f"{x['spoof_anon'].status_code} {x['spoof_anon'].text[:200]}"
    assert (
        lr.connect_code(x["spoof_buyer"]) == "permission_denied"
    ), f"{x['spoof_buyer'].status_code} {x['spoof_buyer'].text[:200]}"


@then("neither response carries a granted value")
def spoof_no_granted(world: World) -> None:
    x = _x(world)
    for key in ("spoof_anon", "spoof_buyer"):
        assert "granted" not in x[key].text, x[key].text[:200]


# ── service-only scopes ──────────────────────────────────────────────────────
@when("an admin, a buyer, a seller and a labeler each hold a token")
def four_tokens(world: World) -> None:
    _x(world)["tokens"] = [
        _admin_token(world),
        ue.register_user("buyer", "lr_b")["token"],
        ue.register_user("seller", "lr_s")["token"],
        _ready_labeler(world)["token"],
    ]


@then(parsers.parse('none of those tokens contains "{a}" or "{b}"'))
def none_hold(world: World, a: str, b: str) -> None:
    for token in _x(world)["tokens"]:
        held = set(lr.scopes_of(token))
        assert a not in held and b not in held, held


@when(
    parsers.parse(
        'the service principals "{a}", "{b}" and "{c}" each read the ANALYTICS consent of "{name}"'
    )
)
def services_read(world: World, a: str, b: str, c: str, name: str) -> None:
    user = _named(world, name)
    _x(world)["matrix"] = {
        svc: lr.get_user_consent(lr.SERVICE_PRINCIPALS[svc], user["id"])[0] for svc in (a, b, c)
    }


@then(parsers.parse('only "{allowed}" is allowed and the other two get PERMISSION_DENIED'))
def matrix_result(world: World, allowed: str) -> None:
    for svc, code in _x(world)["matrix"].items():
        assert code == ("ok" if svc == allowed else "permission_denied"), _x(world)["matrix"]


@then(parsers.parse('"{name}" holds no new session or token from that call'))
def no_token_issued(world: World, name: str) -> None:
    x = _x(world)
    user = _named(world, name)
    assert "token" not in json.dumps(x["cdata"]).lower()
    assert ue.active_session_count(user["token"]) == x["sessions_before"]


# ── non-gating NFR ───────────────────────────────────────────────────────────
@when("10 labelers are created and 20 consent lookups are made")
def measure(world: World) -> None:
    x = _x(world)
    admin = _admin_principal(world)
    user = _named(world, "B")
    create_s, consent_s = [], []
    for _ in range(10):
        start = time.perf_counter()
        code, _ = lr.create_labeler(admin, lr.fresh_username("nfr"))
        create_s.append(time.perf_counter() - start)
        assert code == "ok", code
    for _ in range(20):
        start = time.perf_counter()
        code, _ = lr.get_user_consent(lr.SERVICE_PRINCIPALS["service-team-eval"], user["id"])
        consent_s.append(time.perf_counter() - start)
        assert code == "ok", code
    x["p95"] = (lr.p95_ms(create_s), lr.p95_ms(consent_s))


@then("the CreateLabeler p95 and the GetUserConsent p95 are recorded in the scenario log")
def record_p95(world: World) -> None:
    create_ms, consent_ms = _x(world)["p95"]
    world.logger.info(
        f"NFR CreateLabeler p95={create_ms:.0f}ms GetUserConsent p95={consent_ms:.0f}ms"
    )
    assert create_ms > 0 and consent_ms > 0
