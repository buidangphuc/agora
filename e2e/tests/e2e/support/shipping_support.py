"""The sending province of a listing: `listing` copies it from the shop, so a new shop takes a moment."""

from __future__ import annotations

from src.api.services import address_units
from src.constants import gateway_endpoints as ep
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.srm_support import eventually

COPY_S = 60.0


def ship_from_of(listing_id: str) -> str:
    resp = ue.call(ep.LISTING_GET, {"id": listing_id})
    assert resp.status_code == 200, f"GetListing {resp.status_code}: {resp.text[:300]}"
    return ue.body_of(resp)["listing"].get("shipFromProvince", "PROVINCE_UNSPECIFIED")


def wait_ship_from(listing_id: str, province: str) -> None:
    code = address_units(province)["province"]
    eventually(
        lambda: ship_from_of(listing_id) == code,
        f"listing {listing_id} sent from {province}",
        COPY_S,
    )
