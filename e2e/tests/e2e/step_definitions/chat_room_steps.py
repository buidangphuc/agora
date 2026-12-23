"""Steps for chat/chat_room_access.feature and chat/chat_thread_listing.feature.

Black box through the gateway and the buyer app with real users. The thread is opened by the shared
step of chat_seller_ownership_steps; the actors come from content_erasure_steps.
"""

from __future__ import annotations

import uuid

import httpx
from playwright.sync_api import expect
from pytest_bdd import given, parsers, then

from src.constants import PageName, timeouts
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.listing_image_upload_steps import PNG
from tests.e2e.support import oic_order_support as s
from tests.e2e.support.world import World

OPEN_LIMIT_S = 20.0


def _thread(oic) -> dict:
    thread = s.ok(oic.data["cso"]["resp"]).get("thread") or {}
    assert thread.get("id"), oic.data["cso"]["resp"].text
    return thread


def _open_room(oic, name: str) -> tuple[int, str]:
    """Status of the live-room request and, when it is open, the name of its first event."""
    with httpx.stream(
        "GET",
        f"{oic.gateway}/api/events/live",
        params={"room": f"chat:{_thread(oic)['id']}"},
        headers={"Authorization": f"bearer {oic.actors[name].token}"},
        timeout=OPEN_LIMIT_S,
    ) as resp:
        if resp.status_code != httpx.codes.OK:
            return resp.status_code, ""
        first = next((line for line in resp.iter_lines() if line.startswith("event: ")), "")
        return resp.status_code, first.removeprefix("event: ")


@given(parsers.parse('a seller "{name}" with a listing "{listing}" that has a picture'))
def listing_with_picture(oic, name: str, listing: str) -> None:
    seller = s.register(oic, name, "seller")
    title = f"[CHAT] {listing} {uuid.uuid4().hex[:6]}"
    image_key = f"e2e/chat/{uuid.uuid4().hex}.png"
    created = s.ok(
        s.post(
            oic,
            seller,
            s.LISTING,
            "CreateListing",
            {
                "listing": {
                    "title": title,
                    "categoryId": "cat-electronics",
                    "price": 100_000,
                    "stock": 10,
                    "status": "LISTING_STATUS_PUBLISHED",
                    "currency": "VND",
                    "description": "chat thread e2e",
                    "imageKeys": [image_key],
                }
            },
        )
    ).get("listing", {})
    assert created.get("id"), created
    oic.listings[listing] = {
        "id": created["id"],
        "seller": seller,
        "title": title,
        "image_key": image_key,
    }


@then(parsers.parse('"{name}" gets the connected event of the thread\'s live room'))
def room_opens(oic, name: str) -> None:
    assert _open_room(oic, name) == (httpx.codes.OK, "connected")


@then(parsers.parse('"{name}" is refused the thread\'s live room with status {status:d}'))
def room_refused(oic, name: str, status: int) -> None:
    got, _ = _open_room(oic, name)
    assert got == status, f"the live room answered {got}, want {status}"


@then(parsers.parse('the inbox of "{name}" shows the title and the picture of "{listing}"'))
def inbox_shows_listing(oic, world: World, name: str, listing: str) -> None:
    product = oic.listings[listing]
    world.page.route(
        "**/listing-images/**",
        lambda route: route.fulfill(status=200, content_type="image/png", body=PNG),
    )
    world.add_cleanup(lambda: world.page.unroute_all(behavior="ignoreErrors"))
    world.context.add_cookies(session_cookies(world.settings, oic.actors[name].token))
    world.navigate_to(PageName.CHAT)
    inbox = world.page.get_by_role("main")
    expect(inbox.get_by_text(product["title"]).first).to_be_visible(timeout=timeouts.DEFAULT)
    picture = inbox.get_by_role("img", name=product["title"]).first
    expect(picture).to_be_visible(timeout=timeouts.DEFAULT)
    assert (picture.get_attribute("src") or "").endswith(product["image_key"])
