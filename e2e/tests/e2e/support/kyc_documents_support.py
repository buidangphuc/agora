"""Black-box helpers for KYC documents (change verification-kyc-documents, initiative trust-legal).

Everything goes through the gateway as a client would (CreateKycUploadUrl, presigned PUT, SubmitKyc).
The upload URL is used as returned, so the environment signs it for a storage host that the runner
reaches (STORAGE_PUBLIC_ENDPOINT).
"""

from __future__ import annotations

import base64
import json
import os
import time
from datetime import datetime, timezone

import httpx

from src.utils import data as fake

DLQ_TOPIC = "identity.events.verification.dlq"
PASSWORD = "Sup3r-secret-pass!"


def http_put(url: str, body: bytes, content_type: str) -> httpx.Response:
    return httpx.put(url, content=body, headers={"Content-Type": content_type}, timeout=60)


def jwt_sub(token: str) -> str:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload))["sub"]


def parse_ts(value: str) -> datetime:
    return datetime.fromisoformat(value.replace("Z", "+00:00")).astimezone(timezone.utc)


def register(world, role: str = "seller") -> tuple[str, str]:
    username = fake.unique_username()
    token = world.service_factory.auth.register(username, PASSWORD, role=role)
    return token, jwt_sub(token)


def upload_doc(
    svc, content: bytes | None = None, content_type: str = "image/jpeg"
) -> tuple[str, bytes]:
    """CreateKycUploadUrl then PUT the exact granted bytes; returns (doc_ref, bytes)."""
    body = content if content is not None else os.urandom(2048)
    resp = svc.create_kyc_upload_url_response(content_type, len(body))
    assert resp.status_code == 200, f"CreateKycUploadUrl failed: {resp.status_code} {resp.text}"
    grant = resp.json()
    put = http_put(grant["uploadUrl"], body, content_type)
    assert (
        200 <= put.status_code < 300
    ), f"PUT to the upload URL failed: {put.status_code} {put.text}"
    return grant["docRef"], body


def submit_with_uploads(
    svc, docs: int = 1, document_type: str = "KYC_DOCUMENT_TYPE_NATIONAL_ID"
) -> tuple[str, list[str], list[bytes]]:
    """Upload `docs` objects and SubmitKyc with them; returns (submission id, refs, bodies)."""
    refs: list[str] = []
    bodies: list[bytes] = []
    for _ in range(docs):
        ref, body = upload_doc(svc)
        refs.append(ref)
        bodies.append(body)
    resp = svc.submit_kyc_response(document_type, refs[0], refs[1:])
    assert resp.status_code == 200, f"SubmitKyc failed: {resp.status_code} {resp.text}"
    return resp.json()["id"], refs, bodies


def poll(predicate, timeout_s: float, what: str, interval_s: float = 2.0):
    deadline = time.monotonic() + timeout_s
    while True:
        value = predicate()
        if value:
            return value
        if time.monotonic() >= deadline:
            raise AssertionError(f"timed out after {timeout_s:.0f}s waiting for {what}")
        time.sleep(interval_s)
