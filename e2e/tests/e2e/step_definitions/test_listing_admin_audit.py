"""Binds seller/listing_admin_audit.feature (change moderation-rights).

Black box through the gateway (Connect JSON). Audit assertions go through support/audit_support.
"""

from __future__ import annotations

import httpx
from pytest_bdd import given, scenarios, then, when

from config.settings import get_settings
from src.utils import data as fake
from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World

scenarios("seller/listing_admin_audit.feature")

PASSWORD = "Sup3r-secret-pass!"
LISTING = "/platform.listing.v1.ListingService"
TITLE = "Owner only original"


def _x(world: World) -> dict:
    return world.state.extra


def _call(token: str | None, method: str, body: dict) -> httpx.Response:
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    url = f"{get_settings().gateway_url.rstrip('/')}{LISTING}/{method}"
    return httpx.post(url, json=body, headers=headers, timeout=30)


def _stored(token: str, listing_id: str) -> dict:
    resp = _call(token, "GetListing", {"id": listing_id})
    assert resp.status_code == 200, f"GetListing failed: {resp.status_code} {resp.text}"
    return resp.json()["listing"]


@given("a seller owns a listing that the admin does not")
def seller_listing(world: World) -> None:
    token = world.service_factory.auth.register(fake.unique_username(), PASSWORD, role="seller")
    resp = _call(
        token,
        "CreateListing",
        {
            "listing": {
                "title": TITLE,
                "categoryId": "cat-electronics",
                "price": 5_000_000,
                "stock": 10,
                "status": "LISTING_STATUS_PUBLISHED",
                "currency": "VND",
            }
        },
    )
    assert resp.status_code == 200, f"CreateListing failed: {resp.status_code} {resp.text}"
    listing_id = resp.json()["listing"]["id"]
    _x(world).update(
        oo_owner=token, oo_listing=listing_id, oo_before=_stored(token, listing_id)
    )
    world.add_cleanup(lambda: _call(token, "DeleteListing", {"id": listing_id}))


@when("the marketplace owner sends an update and a delete for that listing through the gateway")
def admin_writes(world: World) -> None:
    st = _x(world)
    admin = aud.admin_token(world)
    changed = {**st["oo_before"], "title": "Admin renamed", "price": "1000"}
    st["oo_responses"] = [
        _call(admin, "UpdateListing", {"listing": changed}),
        _call(admin, "DeleteListing", {"id": st["oo_listing"]}),
    ]


@then("both calls answer HTTP 403")
def both_refused(world: World) -> None:
    for resp in _x(world)["oo_responses"]:
        assert resp.status_code == 403, f"{resp.status_code} {resp.text[:300]}"


@then("the listing is unchanged")
def unchanged(world: World) -> None:
    st = _x(world)
    got = _stored(st["oo_owner"], st["oo_listing"])
    for key in ("title", "price", "status", "stock"):
        assert got.get(key) == st["oo_before"].get(key), f"{key}: {got} != {st['oo_before']}"


@then("the audit log holds no event for the listing")
def no_event(world: World) -> None:
    aud.assert_no_event(world, target_type="listing", target_id=_x(world)["oo_listing"])
