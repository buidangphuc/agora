"""Steps for notification/c1_delivery_faults.feature (notification-delivery-hardening).

The scenario stops Kafka, so it is tagged `@destructive`: it runs only in the serial lane, and the
teardown restores what it stopped.
"""

from __future__ import annotations

import time

from pytest_bdd import then, when

from tests.e2e.flows import stop_container
from tests.e2e.step_definitions.journey_steps import (
    _buyer,
    _find_notifications,
)
from tests.e2e.support import c1_support as c1
from tests.e2e.support.world import World

_DELIVERY_WINDOW_S = 90
_SETTLE_S = 8


def _x(world: World) -> dict:
    return world.state.extra


def _start_after(world: World, name: str, restore, wait) -> None:  # noqa: ANN001
    """Register teardown that starts `name` again (idempotent) and waits for it."""

    def _restore() -> None:
        restore()
        wait()

    world.add_cleanup(_restore)


# ── notification-delivery-hardening: outbox, restart, names ──────────────────────
@when("Kafka is stopped")
def kafka_stopped(world: World) -> None:
    restore = stop_container(c1.redpanda_container())
    _x(world)["restore_kafka"] = restore
    _start_after(world, "kafka", restore, c1.wait_kafka_ready)


@when("Kafka is started again")
def kafka_started(world: World) -> None:
    _x(world)["restore_kafka"]()
    c1.wait_kafka_ready()


@then("the buyer receives exactly one chat notification for the seller's reply")
def buyer_one_chat_notification_after_recovery(world: World) -> None:
    thread_id = _x(world)["chat_thread_id"]
    deadline = time.monotonic() + _DELIVERY_WINDOW_S
    found: list[dict] = []
    while time.monotonic() < deadline:
        found = _find_notifications(
            world, _buyer(world), "NOTIFICATION_TYPE_CHAT", f"/chat/{thread_id}"
        )
        if found:
            break
        time.sleep(3)
    assert found, f"no chat notification within {_DELIVERY_WINDOW_S}s after Kafka recovered"
    time.sleep(_SETTLE_S)  # a duplicate relay would land inside the settle window
    found = _find_notifications(
        world, _buyer(world), "NOTIFICATION_TYPE_CHAT", f"/chat/{thread_id}"
    )
    assert len(found) == 1, f"expected exactly one chat notification, got {found}"
    assert found[0].get("body") == _x(world)["chat_reply"], found[0]
