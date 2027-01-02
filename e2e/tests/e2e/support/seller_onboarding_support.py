"""E2E helper for identity-seller-onboarding (initiative p10-backend-gaps).

Black box through the gateway. Direct access outside the gateway is limited to reading the
user row's terms columns (identity_db) and reading `identity.events` from Kafka.

Env: SELLER_TERMS_VERSION (current terms version, default 2026-11-02), POSTGRES_CONTAINER,
KAFKA_BROKERS.
"""

from __future__ import annotations

import os
import time

import httpx

from tests.e2e.support import user_enforcement_support as ue

CREATE_LISTING = "/platform.listing.v1.ListingService/CreateListing"


def current_terms() -> str:
    return os.getenv("SELLER_TERMS_VERSION", "2026-11-02")


def code(resp: httpx.Response) -> str:
    return ue.code_of(resp).lower()


def roles_of(world, user_id: str) -> list[str]:
    return sorted(ue.stored_user(world, user_id).get("roles", []))


def scopes_of(token: str) -> list[str]:
    raw = ue.claims(token).get("scopes", [])
    return raw.split() if isinstance(raw, str) else list(raw)


def create_listing(token: str) -> httpx.Response:
    body = {
        "listing": {
            "title": f"so e2e {time.time_ns()}",
            "categoryId": "cat-electronics",
            "price": 100000,
            "stock": 1,
            "status": "LISTING_STATUS_PUBLISHED",
            "currency": "VND",
            "description": "seller onboarding e2e",
        }
    }
    return ue.call(CREATE_LISTING, body, token)
