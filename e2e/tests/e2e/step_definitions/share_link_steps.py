from __future__ import annotations

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from tests.e2e.step_definitions import referral_reward_steps as rr
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import referral_support as rf

SHARING = "/platform.sharing.v1.SharingService"


def _share(oic, name: str, kind: str, target: str, utm: dict[str, str] | None = None) -> str:
    body = {"targetKind": f"SHARE_TARGET_TYPE_{kind}", "targetId": target, "utm": utm or {}}
    code = s.ok(s.post(oic, oic.actors[name], SHARING, "CreateShareLink", body)).get("shortCode")
    assert code, body
    return code


def _location(code: str) -> str:
    url = f"{get_settings().base_url.rstrip('/')}/s/{code}"
    resp = httpx.get(url, follow_redirects=False, timeout=20)
    assert resp.status_code == 307, f"{resp.status_code} {resp.text[:200]}"
    return resp.headers["location"]


@given(parsers.parse('a sharing buyer "{name}" with an invite link'))
def buyer_with_invite(oic, name: str) -> None:
    actor = s.register(oic, name, "buyer")
    code = rf.create_code(oic, actor)
    utm = {"utm_source": "referral", "utm_medium": "invite"}
    oic.data["invite"] = _share(oic, name, "REFERRAL", code, utm)


@when(parsers.parse('"{name}" shares the listing twice'))
def shares_twice(oic, name: str) -> None:
    listing = oic.listings[rr.LISTING]["id"]
    oic.data["shared"] = [_share(oic, name, "LISTING", listing) for _ in range(2)]


@then("both shares have the same short code")
def same_code(oic) -> None:
    first, second = oic.data["shared"]
    assert first == second, oic.data["shared"]


@then(parsers.parse('"{name}" lists that link and the invite link'))
def lists_both(oic, name: str) -> None:
    body = s.ok(s.post(oic, oic.actors[name], SHARING, "ListMyShareLinks", {}))
    codes = sorted(link["shortCode"] for link in body.get("links", []))
    assert codes == sorted([oic.data["shared"][0], oic.data["invite"]]), body


@when(parsers.parse('"{name}" deletes that link'))
def deletes(oic, name: str) -> None:
    code = oic.data["shared"][0]
    s.ok(s.post(oic, oic.actors[name], SHARING, "DeleteShareLink", {"shortCode": code}))


@then("the deleted code is not found and its short address leads to the home page")
def deleted(oic) -> None:
    code = oic.data["shared"][0]
    resp = s.post(oic, None, SHARING, "ResolveShareLink", {"shortCode": code})
    assert s.code_of(resp) == "not_found", resp.text
    assert _location(code) == "/"


@then("the invite link still leads to the sign-up page")
def invite_stays(oic) -> None:
    location = _location(oic.data["invite"])
    assert location.startswith("/register?ref="), location
