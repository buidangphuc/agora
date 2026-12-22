"""KYC documents (change verification-kyc-documents): upload, submit, review, queue, badges, retention, erasure.

Drives the gateway Connect API; storage, verification_db clock shifts and Kafka go through
support/kyc_documents_support. Sellers are named ("A", "B", ...) per scenario; the admin is the seeded one
("an admin is logged in" lives in common_steps).
"""

from __future__ import annotations

import time
import uuid

import httpx
from pytest_bdd import given, parsers, then, when

from src.api.services.verification_service import VerificationService
from tests.e2e.support import audit_support as aud
from tests.e2e.support import kyc_documents_support as kyc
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


def _last_sub(person: dict) -> str:
    return person["subs"][-1]


def _submit(person: dict, docs: int = 1) -> str:
    sub_id, refs, bodies = kyc.submit_with_uploads(person["svc"], docs)
    person["subs"].append(sub_id)
    person["sub_refs"].append(refs)
    person["sub_bodies"].append(bodies)
    return sub_id


def _review(world: World, sub_id: str, decision: str, reason: str | None = None) -> httpx.Response:
    return _admin_svc(world).review_kyc_response(sub_id, decision, reason)


# ── Givens ────────────────────────────────────────────────────────────────


@given(parsers.parse('seller "{name}" is registered'))
def seller_registered(world: World, name: str) -> None:
    _person(world, name)


@given(parsers.parse('seller "{name}" has uploaded {n:d} documents'))
def seller_uploaded(world: World, name: str, n: int) -> None:
    p = _person(world, name)
    p["refs"] = []
    p["bodies"] = []
    for _ in range(n):
        ref, body = kyc.upload_doc(p["svc"])
        p["refs"].append(ref)
        p["bodies"].append(body)


@given(parsers.parse('seller "{name}" has a pending KYC submission'))
def seller_has_pending(world: World, name: str) -> None:
    _submit(_person(world, name))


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


def _mark_sweep(world: World, name: str, sub_idx: int, days: int) -> None:
    p = _person(world, name)
    if days > 90:
        _x(world).setdefault("sweep_keys", []).extend(p["sub_refs"][sub_idx])


@given(parsers.parse('the rejection of seller "{name}" happened {days:d} days ago'))
def rejection_ago(world: World, name: str, days: int) -> None:
    p = _person(world, name)
    kyc.psql(
        f"UPDATE kyc_submissions SET reviewed_at = now() - interval '{days} days' "
        f"WHERE id = {kyc.lit(_last_sub(p))}"
    )
    _mark_sweep(world, name, -1, days)


# ── Whens ─────────────────────────────────────────────────────────────────


@when(parsers.parse('seller "{name}" requests an upload URL for "{ctype}" of {size:d} bytes'))
def seller_requests_url(world: World, name: str, ctype: str, size: int) -> None:
    p = _person(world, name)
    resp = _set(world, p["svc"].create_kyc_upload_url_response(ctype, size))
    if resp.status_code == 200:
        p["grant"] = resp.json()
        p["grant_size"] = size


@when(parsers.parse('seller "{name}" uploads {size:d} bytes of "{ctype}" to the upload URL'))
def seller_uploads(world: World, name: str, size: int, ctype: str) -> None:
    grant = _person(world, name).get("grant")
    assert (
        grant
    ), f"no upload grant was issued: {_x(world)['resp'].status_code} {_x(world)['resp'].text}"
    _x(world)["storage_resp"] = kyc.http_put(grant["uploadUrl"], b"x" * size, ctype)


@when(parsers.parse('seller "{name}" submits KYC with the uploaded documents'))
def seller_submits(world: World, name: str) -> None:
    p = _person(world, name)
    resp = _set(world, p["svc"].submit_kyc_response("national_id", p["refs"][0], p["refs"][1:]))
    if resp.status_code == 200:
        p["subs"].append(resp.json()["id"])
        p["sub_refs"].append(list(p["refs"]))


@when(parsers.parse('the admin requests document {idx:d} of the submission of seller "{name}"'))
def admin_requests_doc(world: World, idx: int, name: str) -> None:
    resp = _set(
        world, _admin_svc(world).get_kyc_document_url_response(_last_sub(_person(world, name)), idx)
    )
    _x(world)["doc_asked_at"] = time.monotonic()
    if resp.status_code == 200:
        _x(world)["doc_url"] = resp.json().get("url")


@when("team-audit is stopped")
def audit_stopped(world: World) -> None:
    aud.stop_audit(world)


@when("team-audit is started again")
def audit_started(world: World) -> None:
    aud.start_audit(world)


@when(
    parsers.parse(
        'an anonymous client requests the first object of seller "{name}" without a signature'
    )
)
def anon_object(world: World, name: str) -> None:
    key = _person(world, name)["sub_refs"][0][0]
    _x(world)["storage_resp"] = httpx.get(f"{kyc.s3_endpoint()}/{kyc.BUCKET}/{key}", timeout=30)


@when(
    parsers.parse(
        'an anonymous caller asks for the public badges of sellers "{a}", "{b}", "{c}" and an unknown id'
    )
)
def anon_badges_named(world: World, a: str, b: str, c: str) -> None:
    ids = [_person(world, n)["id"] for n in (a, b, c)] + [str(uuid.uuid4())]
    _x(world)["badge_ids"] = ids
    _set(world, _anon().get_public_badges_response(ids))


@when("the retention sweeper has run")
def sweeper_has_run(world: World) -> None:
    keys = _x(world)["sweep_keys"]
    kyc.trigger_sweep()
    kyc.poll(
        lambda: not any(kyc.object_exists(k) for k in keys),
        kyc.sweep_wait_s(),
        "the retention sweeper to delete the 91 day old objects",
    )


@when('UserErased for seller "A" is published on identity.events')
def publish_erased(world: World) -> None:
    _x(world)["erased_event"] = kyc.publish_user_erased(_person(world, "A")["id"])


# ── Thens ─────────────────────────────────────────────────────────────────


@then("the call succeeds")
def call_succeeds(world: World) -> None:
    resp: httpx.Response = _x(world)["resp"]
    assert resp.status_code == 200, f"expected 200, got {resp.status_code}: {resp.text}"


@then(parsers.parse('the call fails with code "{code}"'))
def call_fails(world: World, code: str) -> None:
    resp: httpx.Response = _x(world)["resp"]
    assert resp.status_code >= 400, f"expected failure {code}, got {resp.status_code}: {resp.text}"
    got = _json(resp).get("code")
    assert got == code, f"expected code {code}, got {got}: {resp.status_code} {resp.text}"


@then(parsers.parse("the storage endpoint answers {status:d}"))
def storage_answers(world: World, status: int) -> None:
    resp: httpx.Response = _x(world)["storage_resp"]
    assert resp.status_code == status, f"storage answered {resp.status_code}: {resp.text[:300]}"


@then("no object exists under the doc_ref")
def no_object_under_doc_ref(world: World) -> None:
    ref = _person(world, "A")["grant"]["docRef"]
    assert not kyc.object_exists(ref), f"object {ref} must not exist"


@then(parsers.parse('the submission status is "{status}"'))
def submission_status(world: World, status: str) -> None:
    assert _body(world).get("status") == status, _body(world)


@then(parsers.parse('seller "{name}" reads verification status "{status}"'))
def seller_reads_status(world: World, name: str, status: str) -> None:
    res = _person(world, name)["svc"].get_verification_status()
    assert res.get("status") == status, f"status {res}, want {status}"
    _x(world)["status_res"] = res


@then(parsers.parse('the reject_reason_code is "{code}"'))
def reject_reason(world: World, code: str) -> None:
    assert _x(world)["status_res"].get("rejectReasonCode") == code, _x(world)["status_res"]


@then("the document link expires in 5 minutes")
def doc_link_expiry(world: World) -> None:
    ahead = kyc.seconds_ahead(_body(world)["expiresAt"])
    assert abs(ahead - 5 * 60) <= 30, f"expires_at is {ahead:.0f}s ahead, want 300 +-30"


@then("a GET of the document link returns the uploaded bytes")
def doc_link_bytes(world: World) -> None:
    p = _person(world, "A")
    got = kyc.http_get(_x(world)["doc_url"])
    assert got.status_code == 200, f"GET answered {got.status_code}: {got.text[:200]}"
    assert got.content == p["sub_bodies"][-1][0], "the document link must serve the uploaded bytes"


@then(
    parsers.parse(
        'exactly one kyc.document_view audit event exists for the submission of seller "{name}" by the admin'
    )
)
def one_view_event(world: World, name: str) -> None:
    event = aud.assert_one_event(
        world,
        target_type=TARGET,
        target_id=_last_sub(_person(world, name)),
        action="kyc.document_view",
        actor_id=kyc.jwt_sub(_x(world)["kyc_admin_token"]),
    )
    assert "kyc/" not in str(
        event.get("metadata")
    ), f"audit metadata must not hold the key: {event}"


@then("the response contains no url")
def no_url(world: World) -> None:
    assert not _body(world).get("url"), _body(world)


@then("the kyc-documents bucket has default server-side encryption")
def bucket_encrypted(world: World) -> None:
    conf = kyc.s3().get_bucket_encryption(Bucket=kyc.BUCKET)
    rules = conf["ServerSideEncryptionConfiguration"]["Rules"]
    assert rules and rules[0]["ApplyServerSideEncryptionByDefault"]["SSEAlgorithm"], rules


@then(parsers.parse('{n:d} badge entries are returned with verified true only for seller "{name}"'))
def badges_only_verified(world: World, n: int, name: str) -> None:
    badges = _body(world).get("badges", [])
    assert len(badges) == n, badges
    verified = {b["userId"] for b in badges if b.get("verified")}
    assert verified == {_person(world, name)["id"]}, badges


@then(parsers.parse('no object of the submission of seller "{name}" exists'))
def no_objects_of_sub(world: World, name: str) -> None:
    for key in _person(world, name)["sub_refs"][-1]:
        assert not kyc.object_exists(key), f"{key} should have been swept"


@then(
    parsers.parse(
        'the admin requesting document {idx:d} of the submission of seller "{name}" fails with code "{code}"'
    )
)
def admin_doc_fails(world: World, idx: int, name: str, code: str) -> None:
    resp = _admin_svc(world).get_kyc_document_url_response(_last_sub(_person(world, name)), idx)
    assert (
        resp.status_code >= 400 and _json(resp).get("code") == code
    ), f"{resp.status_code} {resp.text}"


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
