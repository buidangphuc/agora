"""KYC documents (change verification-kyc-documents): upload, submit, review, queue, badges, retention, erasure.

Drives the gateway Connect API; storage, verification_db clock shifts and Kafka go through
support/kyc_documents_support. Sellers are named ("A", "B", ...) per scenario; the admin is the seeded one
("an admin is logged in" lives in common_steps).
"""

from __future__ import annotations

import os
import uuid

import httpx
from pytest_bdd import given, parsers, then, when

from src.api.services.verification_service import VerificationService
from tests.e2e.support import audit_support as aud
from tests.e2e.support import kyc_documents_support as kyc
from tests.e2e.support.admin_vouchers_support import error_info
from tests.e2e.support.world import World

TARGET = "kyc_submission"
PENDING = "VERIFICATION_STATUS_PENDING"


def _x(world: World) -> dict:
    return world.state.extra


def _people(world: World) -> dict:
    return _x(world).setdefault("kyc_people", {})


def _person(world: World, name: str) -> dict:
    people = _people(world)
    if name not in people:
        token, user_id = kyc.register(world, "seller")
        people[name] = {
            "token": token,
            "id": user_id,
            "svc": VerificationService(token=token),
            "refs": [],
            "subs": [],
            "sub_refs": [],
            "sub_bodies": [],
        }
    return people[name]


def _admin_svc(world: World) -> VerificationService:
    user = world.state.current_user
    token = user.token if user is not None and user.token else aud.admin_token(world)
    _x(world)["kyc_admin_token"] = token
    return VerificationService(token=token)


def _anon() -> VerificationService:
    return VerificationService(token=None)


def _set(world: World, resp: httpx.Response) -> httpx.Response:
    _x(world)["resp"] = resp
    return resp


def _json(resp: httpx.Response) -> dict:
    try:
        data = resp.json()
    except ValueError:
        return {}
    return data if isinstance(data, dict) else {}


def _body(world: World) -> dict:
    return _json(_x(world)["resp"])


def _submit(person: dict, docs: int = 1) -> str:
    sub_id, refs, bodies = kyc.submit_with_uploads(person["svc"], docs)
    person["subs"].append(sub_id)
    person["sub_refs"].append(refs)
    person["sub_bodies"].append(bodies)
    return sub_id


def _review(world: World, sub_id: str, decision: str, reason: str | None = None) -> httpx.Response:
    reject_reason = f"KYC_REJECT_REASON_{reason.upper()}" if reason else None
    return _admin_svc(world).review_kyc_response(sub_id, decision, reject_reason)


# ── Givens ────────────────────────────────────────────────────────────────


@given(parsers.parse('seller "{name}" has a pending KYC submission'))
def seller_has_pending(world: World, name: str) -> None:
    p = _person(world, name)
    sub_id, p["upload_url"], p["upload_size"] = kyc.submit_keeping_url(p["svc"])
    p["subs"].append(sub_id)


@given(parsers.parse('seller "{name}" has a verified KYC submission'))
def seller_has_verified(world: World, name: str) -> None:
    p = _person(world, name)
    sub_id = _submit(p)
    resp = _review(world, sub_id, "approve")
    assert resp.status_code == 200, resp.text


@given(parsers.parse('seller "{name}" has a rejected KYC submission with reason_code "{reason}"'))
def seller_has_rejected(world: World, name: str, reason: str) -> None:
    p = _person(world, name)
    sub_id = _submit(p)
    resp = _review(world, sub_id, "reject", reason)
    assert resp.status_code == 200, resp.text


@given(
    parsers.parse(
        'seller "{name}" has a rejected second KYC submission with reason_code "{reason}"'
    )
)
def seller_has_rejected_second(world: World, name: str, reason: str) -> None:
    p = _person(world, name)
    sub_id = _submit(p)
    resp = _review(world, sub_id, "reject", reason)
    assert resp.status_code == 200, resp.text


# ── Whens ─────────────────────────────────────────────────────────────────


@when(
    parsers.parse(
        'an anonymous caller asks for the public badges of sellers "{a}", "{b}", "{c}" and an unknown id'
    )
)
def anon_badges_named(world: World, a: str, b: str, c: str) -> None:
    ids = [_person(world, n)["id"] for n in (a, b, c)] + [str(uuid.uuid4())]
    _x(world)["badge_ids"] = ids
    _set(world, _anon().get_public_badges_response(ids))


@when('UserErased for seller "A" is published on identity.events')
def publish_erased(world: World) -> None:
    _x(world)["erased_event"] = kyc.publish_user_erased(_person(world, "A")["id"])


@when(
    parsers.parse(
        'seller "{name}" uploads another file of the same type and size through the first upload URL'
    )
)
def seller_replaces_document(world: World, name: str) -> None:
    p = _person(world, name)
    put = kyc.http_put(p["upload_url"], os.urandom(p["upload_size"]), "image/jpeg")
    assert put.is_success, f"PUT to the first upload URL failed: {put.status_code} {put.text}"


# ── Thens ─────────────────────────────────────────────────────────────────


@then(
    parsers.parse(
        'the admin cannot open or approve the submission of seller "{name}" because "{reason}"'
    )
)
def admin_is_refused(world: World, name: str, reason: str) -> None:
    sub_id = _person(world, name)["subs"][-1]
    for resp in (
        _admin_svc(world).get_kyc_document_url_response(sub_id),
        _review(world, sub_id, "approve"),
    ):
        assert resp.status_code == 400, f"want failed_precondition: {resp.status_code} {resp.text}"
        assert error_info(resp).get("reason") == reason, resp.text


@then(
    parsers.parse(
        'the admin can still reject the submission of seller "{name}" with reason_code "{reason}"'
    )
)
def admin_still_rejects(world: World, name: str, reason: str) -> None:
    resp = _review(world, _person(world, name)["subs"][-1], "reject", reason)
    assert resp.status_code == 200, resp.text
    assert resp.json().get("status") == "VERIFICATION_STATUS_REJECTED", resp.text


@then("the call succeeds")
def call_succeeds(world: World) -> None:
    resp: httpx.Response = _x(world)["resp"]
    assert resp.status_code == 200, f"expected 200, got {resp.status_code}: {resp.text}"


@then(parsers.parse('seller "{name}" reads verification status "{status}"'))
def seller_reads_status(world: World, name: str, status: str) -> None:
    res = _person(world, name)["svc"].get_verification_status()
    assert res.get("status") == status, f"status {res}, want {status}"
    _x(world)["status_res"] = res


@then(parsers.parse('the reject reason is "{code}"'))
def reject_reason(world: World, code: str) -> None:
    res = _x(world)["status_res"]
    assert res.get("rejectReason") == f"KYC_REJECT_REASON_{code.upper()}", res


@then(parsers.parse('{n:d} badge entries are returned with verified true only for seller "{name}"'))
def badges_only_verified(world: World, n: int, name: str) -> None:
    badges = _body(world).get("badges", [])
    assert len(badges) == n, badges
    verified = {b["userId"] for b in badges if b.get("verified")}
    assert verified == {_person(world, name)["id"]}, badges


@then('within the erasure window no object exists under the key prefix of seller "A"')
def erased_objects(world: World) -> None:
    prefix = f"kyc/{_person(world, 'A')['id']}/"
    kyc.poll(
        lambda: not kyc.keys_under(prefix),
        kyc.erasure_wait_s(),
        f"objects under {prefix} to be erased",
    )


@then('the admin queue holds no submission of seller "A"')
def erased_queue(world: World) -> None:
    uid = _person(world, "A")["id"]
    svc = _admin_svc(world)
    for status in ("VERIFICATION_STATUS_VERIFIED", "VERIFICATION_STATUS_REJECTED", PENDING):
        cursor: str | None = None
        for _ in range(5000):
            resp = svc.list_kyc_submissions_response(status, 100, cursor)
            assert resp.status_code == 200, resp.text
            data = resp.json()
            assert all(
                s.get("userId") != uid for s in data.get("submissions", [])
            ), f"{status} queue still lists {uid}"
            cursor = (data.get("page") or {}).get("nextCursor") or None
            if not cursor:
                break


@then(parsers.parse('the admin reads the verification status of seller "A" as "{status}"'))
def erased_status(world: World, status: str) -> None:
    resp = _admin_svc(world).get_verification_status_response(_person(world, "A")["id"])
    assert resp.status_code == 200, resp.text
    assert resp.json().get("status") == status, resp.text


@then(
    parsers.parse(
        'seller "B" still has {n:d} submissions and all objects of the submission of seller "B" exist'
    )
)
def other_untouched(world: World, n: int) -> None:
    p = _person(world, "B")
    assert kyc.count("kyc_submissions", p["id"]) == n
    for key in p["sub_refs"][-1]:
        assert kyc.object_exists(key), f"{key} must be untouched"
