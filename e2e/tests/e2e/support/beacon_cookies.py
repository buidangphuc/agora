"""The cookies that the browser really sends with a beacon to the gateway."""

from __future__ import annotations

from tests.e2e.support.world import World


def record_requests(world: World) -> list:
    """Every request of the page to /api/track from now on."""
    requests: list = []
    world.page.on("request", lambda r: requests.append(r) if "/api/track" in r.url else None)
    return requests


def cookies_of(request) -> dict[str, str]:  # noqa: ANN001
    header = request.all_headers().get("cookie", "")
    return dict(part.strip().split("=", 1) for part in header.split(";") if "=" in part)
