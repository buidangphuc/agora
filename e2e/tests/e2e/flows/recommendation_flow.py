"""Recommendations through the real flow: people and listings from the API, nothing written to a store.

An environment without a trained model answers Recommend with `unavailable` and the storefront hides
the row. One with a model answers with a request id, and the row shows cards. Both are specified. `RECOMMENDATIONS_TRAINED`
has to say which one this is, and with a model only the second passes. No scenario looks at which
listings come back.
"""

from __future__ import annotations

import time
import uuid
from typing import Any

import httpx

from config.settings import get_settings
from src.api.services import AuthService, GatewayError, ListingService
from src.api.services.recommendation_service import CONTEXT_HOMEPAGE
from src.constants import gateway_endpoints as ep
from src.models import Listing
from src.utils import data as fake

READY_S = 45.0
POLL_S = 1.0
_PUBLISHED = "LISTING_STATUS_PUBLISHED"


def model_is_served() -> bool:
    trained = get_settings().recommendations_trained
    assert trained is not None, (
        "RECOMMENDATIONS_TRAINED is not set: pass true where a trained recommendation model is "
        "served and false where none is"
    )
    return trained


def post_listings(count: int = 3) -> list[Listing]:
    """A new seller posts `count` published listings with stock."""
    token = AuthService().register(
        fake.unique_username("recs_seller"), get_settings().seed_password, "seller"
    )
    service = ListingService(token=token)
    listings = [
        Listing(
            title=f"recs {uuid.uuid4().hex[:10]}",
            category_id="cat-electronics",
            price=fake.price_vnd(),
            stock=10,
            status="published",
        )
        for _ in range(count)
    ]
    for listing in listings:
        assert service.create_listing(listing), "CreateListing returned no id"
    service.close()
    return listings


def _call(service, body: dict[str, Any]) -> httpx.Response:  # noqa: ANN001
    return service.send("POST", ep.RECOMMENDATION_RECOMMEND, json_body=body)


def ask(
    service,  # noqa: ANN001
    context: str = CONTEXT_HOMEPAGE,
    *,
    seed_listing_id: str = "",
    user_id: str = "",
    limit: int = 10,
) -> httpx.Response:
    """Recommend through the gateway. A served generation may need one readiness recheck of ai."""
    body = {
        "context": context,
        "seedListingId": seed_listing_id,
        "userId": user_id,
        "limit": limit,
    }
    deadline = time.monotonic() + READY_S
    while True:
        resp = _call(service, body)
        down = resp.status_code == httpx.codes.SERVICE_UNAVAILABLE
        if not (down and model_is_served()) or time.monotonic() >= deadline:
            return resp
        time.sleep(POLL_S)


def assert_handled(resp: httpx.Response) -> None:
    """An answer that names its request, or `unavailable` while no model is trained."""
    if resp.status_code == httpx.codes.OK:
        body = resp.json()
        assert body.get("requestId") and body.get("placementId") and body.get("modelVersion"), body
        return
    assert resp.status_code == httpx.codes.SERVICE_UNAVAILABLE, f"{resp.status_code}: {resp.text}"
    assert resp.json().get("code") == "unavailable", resp.text
    assert not model_is_served(), "a model is served but Recommend is down"


def listing_ids(resp: httpx.Response) -> list[str]:
    if resp.status_code != httpx.codes.OK:
        return []
    items = sorted(resp.json().get("items") or [], key=lambda item: item.get("rank", 0))
    return [item["listingId"] for item in items]


def has_live_listing(resp: httpx.Response) -> bool:
    """Whether the answer names a listing the storefront can show: published and in stock."""
    service = ListingService()
    try:
        for listing_id in listing_ids(resp):
            try:
                stored = service.get_listing(listing_id)
            except GatewayError:
                continue
            if stored.get("status") == _PUBLISHED and int(stored.get("stock") or 0) > 0:
                return True
        return False
    finally:
        service.close()
