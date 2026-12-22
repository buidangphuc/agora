"""Notification delivery hardening (OpenSpec change `notification-delivery-hardening`).

Reuses the journey / alert / shop-display-name steps; adds only the sender-name
assertion and the team-notification restart. The restart scenario is `@destructive`
(serial only): it restarts the real container named by NOTIFICATION_CONTAINER and the
durable consumer state in Postgres must carry the price baseline across it.
"""

from __future__ import annotations

from pytest_bdd import parsers, then

from config.settings import get_settings
from tests.e2e.step_definitions.journey_steps import _poll_buyer_notification
from tests.e2e.support.world import World

SETTINGS = get_settings()

# Time for the consumer to read the listing's creation snapshot and record its price
# in listing_last_seen before the restart (a redelivered record is also safe: the
# ledger is durable).


@then(parsers.parse('the buyer\'s chat notification title contains "{name}"'))
def chat_title_contains(world: World, name: str) -> None:
    thread_id = world.state.extra["chat_thread_id"]
    found = _poll_buyer_notification(world, "NOTIFICATION_TYPE_CHAT", f"/chat/{thread_id}")
    assert found, "no chat notification for the buyer after the seller's reply"
    title = found[0].get("title", "")
    assert name in title, f"chat notification title {title!r} does not name the shop {name!r}"
