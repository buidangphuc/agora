"""Steps for services/share_link_validation.feature and services/share_link_user_erasure.feature
(change engagement-side-integrity).

Black box through the gateway. created_by is exposed by no RPC, so the erasure scenario reads
share_links.created_by directly in sharing_db and waits on the team-sharing-erasure consumer group.
"""

from __future__ import annotations

import subprocess

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import review_order_support as ros

SHARING = "/platform.sharing.v1.SharingService"
SHARING_GROUP = "team-sharing-erasure"


def _sl(oic) -> dict:
    return oic.data.setdefault("slink", {})


def _create(oic, actor, target_type: str, target_id: str):
    return s.post(
        oic,
        actor,
        SHARING,
        "CreateShareLink",
        {"targetType": target_type, "targetId": target_id, "utm": {"utm_source": "e2e"}},
    )


def _psql(sql: str) -> str:
    res = subprocess.run(
        [
            "docker", "exec", ros.postgres_container(), "psql", "-U", "postgres",
            "-d", "sharing_db", "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        ],
        capture_output=True,
        text=True,
        timeout=90,
    )  # fmt: skip
    assert res.returncode == 0, f"psql failed: {res.stderr.strip()[:400]}"
    return res.stdout.strip()


def _creator(code: str) -> str:
    return _psql(f"SELECT created_by FROM share_links WHERE short_code = {ros.sql_lit(code)}")


@given(parsers.parse('a share link creator "{name}"'))
def sl_creator(oic, name: str) -> None:
    s.register(oic, name, "buyer")


@given(parsers.parse('"{name}" created a share link for target type "{ttype}" and id "{tid}"'))
def sl_created(oic, name: str, ttype: str, tid: str) -> None:
    body = s.ok(_create(oic, oic.actors[name], ttype, tid))
    assert body.get("shortCode"), body
    _sl(oic).setdefault("codes", {})[name] = body["shortCode"]


@given(
    parsers.parse(
        'an anonymous caller created a share link for target type "{ttype}" and id "{tid}"'
    )
)
def sl_anonymous(oic, ttype: str, tid: str) -> None:
    body = s.ok(_create(oic, None, ttype, tid))
    _sl(oic)["anon"] = body["shortCode"]


@given(parsers.parse('the share link of "{name}" records "{who}" as its creator'))
def sl_records_creator(oic, name: str, who: str) -> None:
    assert _creator(_sl(oic)["codes"][name]) == oic.actors[who].user_id


@when(parsers.parse('"{name}" creates a share link for target type "{ttype}" and id "{tid}"'))
def sl_create(oic, name: str, ttype: str, tid: str) -> None:
    _sl(oic)["resp"] = _create(oic, oic.actors[name], ttype, tid)


@when(
    parsers.parse(
        '"{name}" creates a share link for target type "{ttype}" and an id of {n:d} characters'
    )
)
def sl_create_long(oic, name: str, ttype: str, n: int) -> None:
    tid = "t" * n
    _sl(oic)["tid"] = tid
    _sl(oic)["resp"] = _create(oic, oic.actors[name], ttype, tid)


@when(parsers.parse('a UserErased event for "{name}" is consumed by team-sharing'))
def sl_erase(oic, name: str) -> None:
    ev.publish_user_erased(oic.actors[name].user_id)
    stack.wait_group_caught_up(SHARING_GROUP, timeout=ev.CONSUME_WAIT_S)


@then(parsers.parse('the share call is refused with code "{code}"'))
def sl_refused(oic, code: str) -> None:
    resp = _sl(oic)["resp"]
    assert s.code_of(resp) == code, resp.text[:300]


@then("the share call succeeds with a short code")
def sl_ok(oic) -> None:
    body = s.ok(_sl(oic)["resp"])
    assert body.get("shortCode"), body
    _sl(oic)["short"] = body["shortCode"]


@then(parsers.parse("resolving that short code returns the {n:d} character id"))
def sl_resolve_long(oic, n: int) -> None:
    body = s.ok(s.post(oic, None, SHARING, "ResolveShareLink", {"shortCode": _sl(oic)["short"]}))
    assert body.get("targetId") == _sl(oic)["tid"] and len(body["targetId"]) == n, body


@then(parsers.parse('the share link of "{name}" records no creator'))
def sl_no_creator(oic, name: str) -> None:
    code = _sl(oic)["codes"][name]
    got = ev.wait_for(lambda: _creator(code), lambda v: v == "", "created_by was not blanked")
    assert got == ""


def _resolves(oic, code: str, ttype: str, tid: str) -> None:
    body = s.ok(s.post(oic, None, SHARING, "ResolveShareLink", {"shortCode": code}))
    assert body.get("targetType") == ttype and body.get("targetId") == tid, body


@then(
    parsers.parse(
        'the share link of "{name}" still resolves to target type "{ttype}" and id "{tid}"'
    )
)
def sl_still_resolves(oic, name: str, ttype: str, tid: str) -> None:
    _resolves(oic, _sl(oic)["codes"][name], ttype, tid)


@then(
    parsers.parse('the anonymous share link still resolves to target type "{ttype}" and id "{tid}"')
)
def sl_anon_resolves(oic, ttype: str, tid: str) -> None:
    _resolves(oic, _sl(oic)["anon"], ttype, tid)
    assert _creator(_sl(oic)["anon"]) == ""
