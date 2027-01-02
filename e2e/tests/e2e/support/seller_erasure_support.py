"""Gateway helpers for domain/seller_erasure.feature (change domain-seller-erasure)."""

from __future__ import annotations

import uuid
from typing import Any

import httpx

from tests.e2e.support import srm_support as s
from tests.e2e.support import user_enforcement_support as ue

LISTING = "/platform.listing.v1.ListingService/"


def new_seller(prefix: str) -> dict:
    return ue.register_user("seller", prefix)


def payload(title: str) -> dict[str, Any]:
    return {
        "title": title,
        "description": "seller erasure e2e",
        "categoryId": "cat-electronics",
        "price": 100000,
        "stock": 3,
        "status": "LISTING_STATUS_PUBLISHED",
        "currency": "VND",
    }


def post_listing(seller: dict, listing: dict[str, Any]) -> httpx.Response:
    return s.post(LISTING + "CreateListing", {"listing": listing}, seller["token"])


def create_listing(seller: dict) -> tuple[str, str]:
    """A published listing through the gateway; (id, title)."""
    title = f"Erasureprobe{uuid.uuid4().hex[:16]}"
    resp = post_listing(seller, payload(title))
    assert resp.status_code == 200, f"CreateListing {resp.status_code}: {resp.text}"
    return resp.json()["listing"]["id"], title


def get_listing(listing_id: str) -> httpx.Response:
    return s.post(LISTING + "GetListing", {"id": listing_id})


def search_hits(query: str) -> list[str]:
    return s.hit_ids(s.search(query))
