"""identity-data-export: ExportMyData through the gateway (change identity-data-export)."""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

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


@given(
    parsers.parse(
        'an export buyer "{name}" with {a:d} addresses, {s:d} sessions, {e:d} login events and {c:d} consent records'
    )
)
def seeded(world: World, name: str, a: int, s: int, e: int, c: int) -> None:
    _seed(world, name, a, s, e, c)


@when(parsers.parse('"{name}" exports their data through the gateway'))
def export_as(world: World, name: str) -> None:
    resp = de.export(_users(world)[name]["token"])
    _x(world)["exp_resp"] = resp
    if resp.status_code == 200:
        _x(world)["exp_doc"] = de.document(resp)


@then(
    parsers.parse(
        "the export is OK and holds {a:d} addresses, {s:d} sessions, {e:d} login events and {c:d} consents"
    )
)
def holds_counts(world: World, a: int, s: int, e: int, c: int) -> None:
    doc = _doc(world)
    got = (
        len(doc["addresses"]),
        len(doc["sessions"]),
        len(doc["login_history"]),
        len(doc["consents"]),
    )
    assert got == (
        a,
        s,
        e,
        c,
    ), f"addresses/sessions/login_history/consents {got}, want {(a, s, e, c)}"


@then(parsers.parse('the export account user id is the id of "{name}"'))
def account_id(world: World, name: str) -> None:
    assert _doc(world)["account"]["user_id"] == _users(world)[name]["id"]


@then("the export call fails unauthenticated")
def unauthenticated(world: World) -> None:
    resp = _x(world)["exp_resp"]
    assert resp.status_code == 401, f"{resp.status_code}: {resp.text[:200]}"
    assert ue.code_of(resp).lower() == "unauthenticated", resp.text[:200]


@then("the export holds the newest 1000 login events and truncated.login_history is true")
def truncated(world: World) -> None:
    doc = _doc(world)
    assert len(doc["login_history"]) == de.LOGIN_CAP, len(doc["login_history"])
    assert doc["truncated"]["login_history"] is True, doc["truncated"]
    stamps = [
        e.get("at") or e.get("created_at") or e.get("occurred_at") for e in doc["login_history"]
    ]
    assert all(stamps), f"login_history events carry no timestamp: {doc['login_history'][0]}"
    assert stamps == sorted(stamps, reverse=True), "login_history is not newest first"
