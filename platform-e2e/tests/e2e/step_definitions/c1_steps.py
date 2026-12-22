"""c1 e2e track: gaps of notification-delivery-hardening, notify-chat-and-shipment and
ops-cockpit-real-data.

Scenarios that need a REAL fault (Kafka, team-domain, team-notification, team-analytics
or Jaeger stopped) are tagged `@destructive` in the feature files: they run only in the
serial lane, and every teardown restores what it stopped.
"""

from __future__ import annotations

import time

import httpx
from playwright.sync_api import expect
from pytest_bdd import then, when

from src.constants import timeouts
from tests.e2e.flows import stop_container
from tests.e2e.step_definitions.journey_steps import (
    _buyer,
    _find_notifications,
)
from tests.e2e.support import c1_support as c1
from tests.e2e.support.world import World

CHAT_GROUP = "team-notification.chat"
ANALYTICS_GROUP = "team-analytics"
ORDER_TOPIC = "order.events"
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


# ── notify-chat-and-shipment: shipment atomicity and analytics skip ──────────────
# ── ops-cockpit-real-data ────────────────────────────────────────────────────────
def _fetch_admin_metrics(world: World) -> dict:
    token = world.state.current_user.token
    world.service_factory.set_token(token)
    return world.service_factory.metrics.get_cockpit_metrics()


@then("the cockpit page renders the figures the gateway returns for that admin")
def page_renders_gateway_figures(world: World) -> None:
    page = world.page
    metrics = page.get_by_test_id("cockpit_metrics")
    expect(metrics).to_be_visible(timeout=timeouts.DEFAULT)
    api = _fetch_admin_metrics(world)
    seen = _x(world).get("metrics") or {}
    # The page may be one poll behind the API read: accept either snapshot's figure.
    accepted = {
        f"{v:,}"
        for v in (api.get("total_orders_24h"), seen.get("total_orders_24h"))
        if isinstance(v, int)
    }
    assert accepted, f"gateway returned no total_orders_24h for the admin: {api}"
    deadline = time.monotonic() + 15
    text = ""
    while time.monotonic() < deadline:
        text = metrics.inner_text()
        if any(a in text for a in accepted):
            break
        time.sleep(1)
    assert any(a in text for a in accepted), f"HUD does not show {accepted}: {text!r}"
    orders = page.get_by_test_id("cockpit_orders")
    recent = api.get("recent_orders") or []
    if recent:
        expect(orders).to_contain_text(recent[0]["order_id"][:8], timeout=timeouts.DEFAULT)


@when("the cockpit endpoint is called as the admin")
def call_cockpit_as_admin(world: World) -> None:
    _x(world)["metrics"] = _fetch_admin_metrics(world)


@then("within 90 seconds recent_traces contains a trace that opens in the Jaeger UI")
def recent_trace_opens_in_jaeger(world: World) -> None:
    deadline = time.monotonic() + 90
    traces: list[dict] = []
    while time.monotonic() < deadline:
        traces = _fetch_admin_metrics(world).get("recent_traces") or []
        if traces:
            break
        world.service_factory.search.search("laptop")
        time.sleep(3)
    assert traces, "recent_traces stayed empty although requests passed through the gateway"
    trace = traces[0]
    assert trace.get("trace_id") and trace.get("jaeger_url"), f"incomplete trace: {trace}"
    assert trace["trace_id"] in trace["jaeger_url"], trace
    _x(world)["trace"] = trace
    # The id resolves in Jaeger itself (query API behind the same UI link).
    base = trace["jaeger_url"].split("/trace/")[0]
    r = httpx.get(f"{base}/api/traces/{trace['trace_id']}", timeout=10)
    assert (
        r.status_code == httpx.codes.OK
    ), f"Jaeger does not know {trace['trace_id']}: {r.status_code}"
    assert r.json().get("data"), f"Jaeger returned no trace for {trace['trace_id']}"
