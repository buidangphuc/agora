"""Step of recommendations.feature that reads the page markup (surface-recommendations)."""

from __future__ import annotations

from pytest_bdd import then

from tests.e2e.support.world import World


@then("the browser markup carries no ai address or recommendation service client")
def no_ai_in_markup(world: World) -> None:
    content = world.page.content().lower()
    # Server-only surfacing (Rule 1): the browser must never learn ai's
    # address nor ship a recommendation gRPC client.
    for banned in (
        "//ai:",
        "ai:8000",
        ":50060",
        "service-ai",
        "upstream_ai_addr",
        "recommendationservice",
        "recommend_pb",
    ):
        assert banned not in content, f"ai/recs client leaked into the browser: {banned!r}"
