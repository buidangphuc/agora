"""Binds listing/image_upload.feature (capability listing-image-upload)."""

from __future__ import annotations

import os
import uuid

import httpx
from pytest_bdd import given, scenarios, then, when

from src.api.services import ListingService
from tests.e2e.support import kyc_documents_support as storage
from tests.e2e.support.world import World

scenarios("listing/image_upload.feature")

PASSWORD = "Sup3r-secret-pass!"
IMAGE_TYPE = "image/png"
IMAGE_BYTES = 2048
OVERSIZE_BYTES = 11 * 1024 * 1024


def _x(world: World) -> dict:
    return world.state.extra


@given("a seller with an upload URL for a small image")
def seller_with_upload_url(world: World) -> None:
    token = world.service_factory.auth.register(
        f"e2e_seller_{uuid.uuid4().hex[:10]}", PASSWORD, role="seller"
    )
    st = _x(world)
    st["img_svc"] = ListingService(token=token)
    st["img_body"] = os.urandom(IMAGE_BYTES)
    resp = st["img_svc"].image_upload_url_response(IMAGE_TYPE, IMAGE_BYTES)
    assert resp.status_code == 200, f"GetImageUploadUrl {resp.status_code}: {resp.text}"
    st["img_grant"] = resp.json()


@when("the seller uploads a longer file to that URL")
def upload_longer(world: World) -> None:
    st = _x(world)
    st["img_put"] = storage.http_put(
        st["img_grant"]["uploadUrl"], st["img_body"] + b"x", IMAGE_TYPE
    )


@then("storage refuses the upload")
def upload_refused(world: World) -> None:
    resp = _x(world)["img_put"]
    assert resp.status_code == 403, f"PUT {resp.status_code}: {resp.text}"


@when("the seller uploads the announced image to that URL")
def upload_announced(world: World) -> None:
    st = _x(world)
    resp = storage.http_put(st["img_grant"]["uploadUrl"], st["img_body"], IMAGE_TYPE)
    assert resp.is_success, f"PUT {resp.status_code}: {resp.text}"


@then("the image is served at its public URL")
def image_is_public(world: World) -> None:
    target, headers = storage.reach(_x(world)["img_grant"]["publicUrl"])
    resp = httpx.get(target, headers=headers, timeout=30)
    assert resp.status_code == 200, f"GET {resp.status_code}: {resp.text[:200]}"


@then("the seller gets no upload URL for an 11 MB image")
def oversize_refused(world: World) -> None:
    resp = _x(world)["img_svc"].image_upload_url_response(IMAGE_TYPE, OVERSIZE_BYTES)
    assert resp.status_code == 400, f"GetImageUploadUrl {resp.status_code}: {resp.text}"
    assert resp.json().get("code") == "invalid_argument", resp.text
