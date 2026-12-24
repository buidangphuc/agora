"""Helpers for change identity-data-export (initiative trust-legal).

Black box through the gateway (Connect JSON). Seeding uses real RPCs only (Login, CreateAddress,
RecordConsent, RequestAccountDeletion, CreateHandoffCode); one identity_db SELECT reads the
password hash so the export bytes can be checked for it.
"""

from __future__ import annotations

import base64
import json

import httpx

from src.constants import legal_versions as legal
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import user_enforcement_support as ue

RECORD_CONSENT = "/platform.identity.v1.PrivacyService/RecordConsent"


def document(resp: httpx.Response) -> dict:
    assert resp.status_code == 200, f"ExportMyData {resp.status_code}: {resp.text[:300]}"
    return json.loads(raw_bytes(resp))


def raw_bytes(resp: httpx.Response) -> bytes:
    data = ue.body_of(resp).get("data", "")
    return base64.b64decode(data + "=" * (-len(data) % 4))


def record_consents(user: dict, purposes: list[str]) -> None:
    records = [
        {
            "purpose": p,
            "granted": True,
            "version": legal.CURRENT_PRIVACY if "PRIVACY_POLICY" in p else legal.CURRENT_TERMS,
            "source": "account",
        }
        for p in purposes
    ]
    resp = ue.call(RECORD_CONSENT, {"records": records}, user["token"])
    assert resp.status_code == 200, f"RecordConsent {resp.status_code}: {resp.text[:300]}"


def password_hash(user_id: str) -> str:
    return ad.user_row(user_id)["password_hash"]
