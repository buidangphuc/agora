"""Listing pictures put into the object store as a seller does: GetImageUploadUrl, then a signed PUT."""

from __future__ import annotations

import base64

from src.api.services import ListingService
from tests.e2e.support import kyc_documents_support as storage

_PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
)
_PNG_TYPE = "image/png"


def upload_png(svc: ListingService) -> str:
    """Upload a small PNG as the seller of `svc` and return its image key."""
    grant = svc.image_upload_url_response(_PNG_TYPE, len(_PNG))
    assert grant.status_code == 200, f"GetImageUploadUrl {grant.status_code}: {grant.text}"
    put = storage.http_put(grant.json()["uploadUrl"], _PNG, _PNG_TYPE)
    assert put.is_success, f"PUT {put.status_code}: {put.text}"
    return grant.json()["imageKey"]
