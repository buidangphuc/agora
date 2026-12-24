"""Steps for chat/chat_room_access.feature.

Black box through the gateway with real users. The thread is opened by the shared
step of chat_seller_ownership_steps; the actors come from content_erasure_steps.
"""

from __future__ import annotations

import httpx
from pytest_bdd import parsers, then

from tests.e2e.support import oic_order_support as s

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


@then(parsers.parse('"{name}" gets the connected event of the thread\'s live room'))
def room_opens(oic, name: str) -> None:
    assert _open_room(oic, name) == (httpx.codes.OK, "connected")


@then(parsers.parse('"{name}" is refused the thread\'s live room with status {status:d}'))
def room_refused(oic, name: str, status: int) -> None:
    got, _ = _open_room(oic, name)
    assert got == status, f"the live room answered {got}, want {status}"
